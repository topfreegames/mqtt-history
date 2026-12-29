# MqttHistory

[![Build Status](https://travis-ci.org/topfreegames/mqtt-history.svg?branch=master)](https://travis-ci.org/topfreegames/mqtt-history)
[![Coverage Status](https://coveralls.io/repos/github/topfreegames/mqtt-history/badge.svg?branch=master)](https://coveralls.io/github/topfreegames/mqtt-history?branch=master)

An MQTT-based history handler for messages recorded by [mqttbot](https://github.com/topfreegames/mqttbot) in MongoDB

There's also support for messages stored in MongoDB, assuming the message documents contain these **required** fields:
```
{
    "topic": "<mqtt history target topic name>",
    "original_payload": "<message payload>",
    "timestamp": <int64 seconds from Unix epoch>
}
```

V2 returns the messages from Mongo in the following format:
```
{
    "topic": "<mqtt history target topic name>",
    "original_payload": "<message payload>",
    "timestamp": <int64 seconds from Unix epoch>,
    "game_id" : "",
    "player_id": "",
    "blocked" bool,
    "should_moderate": bool, 
    "metadata" : {}, 
    "id": ""
}
```
Use `make setup/mongo` to create indexes on MongoDB for querying messages over 
`user_id` or `topic`, as well as a default 6 month TTL for messages stored in MongoDB.

## Features
- Listen to healthcheck requests
- Retrieve message history from MongoDB when requested by users
- Authorization handling with support for MongoDB or an HTTP Authorization API

## Setup

Make sure you have Go installed on your machine.

You also need to have access to running instances of Mongo.

### Running the application

If you want to run the application locally you can do so by running

```
make deps
make setup/mongo
make run
```

You may need to change the configurations to point to your MQTT
and Mongo servers, or you can use the provided containers, they can be run
by executing `make run-containers`

### Running the tests

The project is integrated with Github Actions and uses docker to run the needed services.

If you are interested in running the tests yourself you will need docker (version 1.10
and up) and docker-compose.

To run the tests simply run `make test`

## Query parameters

The history endpoints accept these query parameters.

| Parameter | Default | Description |
|---|---|---|
| `userid` | none, required | The user that asks for the history. The service checks that this user is authorized on the topic. |
| `from` | the current time | A Unix timestamp **in seconds**. The service returns messages with a timestamp lower than or equal to this value, so it acts as an upper bound. A value in the future returns the most recent messages. |
| `limit` | `mongo.messages.limit` | The largest number of messages to return. |
| `isBlocked` | `false` | Selects moderated messages. `false` returns only messages that moderation allowed. `true` returns only messages that moderation blocked. |

Only `/history/:topic` and `/v2/history/:topic` accept `isBlocked`. The batch endpoints
`/histories` and `/v2/histories` ignore it and always return messages that moderation allowed.

`isBlocked=true` returns documents whose `original_payload` can hold the original text of a
blocked message, which moderation replaced in the `message` field. Use it for moderation
tooling, and not for a game client.

## Authorization

The project supports checking whether a user is authorized to retrieve the message history for a given topic.
This can be done via either MongoDB- or HTTP-based authorization, depending on the configuration.

For MongoDB, which is the default method, the required settings are
```
mongo:
  host: "mongodb://localhost:27017"
  allow_anonymous: false # whether to make authorization checks or not
  database: "mqtt"
```

For HTTP auth, the required settings are
```
httpAuth:
  enabled: true # whether to use HTTP or MongoDB for authorization
  requestURL: "http://localhost:8080/auth" # endpoint to make auth requests
  timeout: 10 # request timeout in seconds
  iam:
    enabled: true # whether to use Basic Auth when accessing the Auth API
    credentials: # credentials for Basic Auth
      username: user
      password: pass
```

### Game check of the `userid`

The player routes can also check that the `userid` has the form `<game>:<id>` and that its game is
the game of the topic (`chat/<game>/room/<room>`). The check runs after the authorization. A batch
request passes only when all the topics that the user is authorized to read belong to the game of the `userid`.

```
userid:
  check:
    mode: "log" # off, log or enforce
```

| Mode | Effect |
|---|---|
| `off` | The default. The service does not check the game. |
| `log` | The service counts every check and logs a warning for a mismatch. Every request passes. |
| `enforce` | Same as `log`, but a mismatch gets HTTP 401. |

The environment variable is `MQTTHISTORY_USERID_CHECK_MODE`. The service does not start with an unknown mode.

The warning names the two games, the route, the host and the user agent. It never contains the player ID
or the room. Each process logs one warning for each distinct result, route and pair of games, with the host and
the user agent of the first request. After 1000 warnings, it logs that it reached the limit and logs no more.

## Observability

### Logs

There is a middleware using the [zap](https://github.com/uber-go/zap) package to log requests with the JSON zap encoder.

All other pieces of code use the [op](https://github.com/op/go-logging) package with a custom format.

⚠️ Only logs formatted as JSON are usually exported to a logging platform, i.e., only the aforementioned middleware is logging correctly and the team should fix this issue.

### Traces

OpenTracing is used to report traces. The client implementation used is Jaeger's.

⚠️ OpenTracing is deprecated, as well as Jaeger's client package. That is, the team should replace OpenTracing with OpenTelemetry and Jaeger's client package with OpenTelemetry's agnostic client package.

## Metrics

Metrics follow the [OpenMetrics](https://openmetrics.io/) standard and are exported with the
[Prometheus client](https://github.com/prometheus/client_golang) package.

The `/metrics` endpoint is served by a **dedicated HTTP server on a separate port**
(default `9090`) and is intentionally NOT registered on the public API (port `8888` locally). This
keeps the metrics endpoint off the public application surface so it can be exposed only to an
internal scraper.

The service exports two metrics:

- `mqtthistory_http_request_duration_seconds`, a histogram of HTTP request durations labelled by
  `route`, `method`, `status` and `gameID`.
- `mqtthistory_userid_check_total`, a counter of the game checks of the `userid` in `log` and `enforce`
  mode. Its labels are `route` and `result` (`match`, `game_mismatch`, `userid_without_game` or
  `topic_without_game`).
