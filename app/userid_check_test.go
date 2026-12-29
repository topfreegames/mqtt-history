// mqtt-history
// https://github.com/topfreegames/mqtt-history
// Licensed under the MIT license:
// http://www.opensource.org/licenses/mit-license
// Copyright © 2016 Top Free Games <backend@tfgco.com>

package app_test

import (
	"fmt"
	"net/http"
	"testing"

	goblin "github.com/franela/goblin"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/spf13/viper"
	"github.com/topfreegames/mqtt-history/app"
	. "github.com/topfreegames/mqtt-history/testing"
)

func userIDCheckCount(result, route string) float64 {
	return testutil.ToFloat64(app.UserIDCheckTotal.WithLabelValues(result, route))
}

func TestUserIDCheck(t *testing.T) {
	g := goblin.Goblin(t)

	RegisterFailHandler(func(m string, _ ...int) { g.Fail(m) })

	cases := []struct {
		name   string
		userID string
		topic  string
		result string
		status int
	}{
		{"the game of the topic", "test:user", "chat/test/room/one", "match", http.StatusOK},
		{"another game", "other:user", "chat/test/room/one", "game_mismatch", http.StatusUnauthorized},
		{"no separator", "service", "chat/test/room/one", "userid_without_game", http.StatusUnauthorized},
		{"two separators", "test:user:extra", "chat/test/room/one", "userid_without_game", http.StatusUnauthorized},
		{"an empty game", ":user", "chat/test/room/one", "userid_without_game", http.StatusUnauthorized},
		{"an empty user", "test:", "chat/test/room/one", "userid_without_game", http.StatusUnauthorized},
		{"a topic without a game", "test:user", "chat/test", "topic_without_game", http.StatusUnauthorized},
	}

	g.Describe("userid check", func() {
		g.Before(func() {
			viper.Set("mongo.allow_anonymous", true)
		})
		g.After(func() {
			viper.Set("mongo.allow_anonymous", false)
		})

		g.It("should pass and count nothing in mode off", func() {
			a := GetDefaultTestApp()
			before := userIDCheckCount("game_mismatch", "HistoryV2")

			status, _ := Get(a, "/v2/history/chat/test/room/one?userid=other:user", t)

			g.Assert(status).Equal(http.StatusOK)
			g.Assert(userIDCheckCount("game_mismatch", "HistoryV2")).Equal(before)
		})

		g.It("should stop the start with an unknown mode", func() {
			defer func() { g.Assert(recover() != nil).IsTrue() }()
			GetTestAppWithConfig(map[string]interface{}{"userid.check.mode": "on"})
		})

		for _, mode := range []string{"log", "enforce"} {
			mode := mode
			for _, test := range cases {
				test := test
				g.It(fmt.Sprintf("should count %s in mode %s", test.name, mode), func() {
					a := GetTestAppWithConfig(map[string]interface{}{"userid.check.mode": mode})
					before := userIDCheckCount(test.result, "HistoryV2")

					status, _ := Get(a, fmt.Sprintf("/v2/history/%s?userid=%s", test.topic, test.userID), t)

					expected := http.StatusOK
					if mode == "enforce" {
						expected = test.status
					}
					g.Assert(status).Equal(expected)
					g.Assert(userIDCheckCount(test.result, "HistoryV2")).Equal(before + 1)
				})
			}
		}

		routes := map[string]string{
			"History":     "/history/chat/test/room/one?",
			"HistoryV2":   "/v2/history/chat/test/room/one?",
			"Histories":   "/histories/chat?topics=test/room/one,other/room/two&",
			"HistoriesV2": "/v2/histories/chat?topics=test/room/one,other/room/two&",
		}
		for route, path := range routes {
			route, path := route, path
			g.It(fmt.Sprintf("should refuse another game on the route %s", route), func() {
				a := GetTestAppWithConfig(map[string]interface{}{"userid.check.mode": "enforce"})
				before := userIDCheckCount("game_mismatch", route)

				status, _ := Get(a, path+"userid=third:user", t)

				g.Assert(status).Equal(http.StatusUnauthorized)
				g.Assert(userIDCheckCount("game_mismatch", route)).Equal(before + 1)
			})
		}

		g.It("should refuse a batch with one topic of another game", func() {
			a := GetTestAppWithConfig(map[string]interface{}{"userid.check.mode": "enforce"})

			status, _ := Get(a, routes["HistoriesV2"]+"userid=test:user", t)

			g.Assert(status).Equal(http.StatusUnauthorized)
		})
	})

	g.Describe("userid check after the authorization", func() {
		g.It("should not count a request that the authorization refused", func() {
			a := GetTestAppWithConfig(map[string]interface{}{"userid.check.mode": "log"})
			before := userIDCheckCount("game_mismatch", "HistoryV2")

			status, _ := Get(a, "/v2/history/chat/test/room/none?userid=other:user", t)

			g.Assert(status).Equal(http.StatusUnauthorized)
			g.Assert(userIDCheckCount("game_mismatch", "HistoryV2")).Equal(before)
		})
	})
}
