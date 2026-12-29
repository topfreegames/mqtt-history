package app

import (
	"fmt"
	"strings"
	"sync"

	"github.com/labstack/echo"
	"github.com/spf13/viper"

	"github.com/topfreegames/mqtt-history/logger"
)

const (
	userIDCheckModeOff     = "off"
	userIDCheckModeLog     = "log"
	userIDCheckModeEnforce = "enforce"

	userIDResultMatch            = "match"
	userIDResultGameMismatch     = "game_mismatch"
	userIDResultUserWithoutGame  = "userid_without_game"
	userIDResultTopicWithoutGame = "topic_without_game"

	maxLoggedUserIDCases = 1000
)

// UserIDCheck is the check that the userid of a player route belongs to the game of the topic.
type UserIDCheck struct {
	Mode   string
	mu     sync.Mutex
	logged map[string]struct{}
}

func loadUserIDCheck(config *viper.Viper) (*UserIDCheck, error) {
	mode := config.GetString("userid.check.mode")
	// YAML reads an unquoted off as the boolean false
	if mode == "false" {
		mode = userIDCheckModeOff
	}
	switch mode {
	case userIDCheckModeOff, userIDCheckModeLog, userIDCheckModeEnforce:
		return &UserIDCheck{Mode: mode, logged: make(map[string]struct{})}, nil
	default:
		return nil, fmt.Errorf("userid.check.mode must be off, log or enforce, got %q", mode)
	}
}

func checkUserID(userID string, topics []string) (result, userGame, topicGame string) {
	userPieces := strings.Split(userID, ":")
	validUser := len(userPieces) == 2 && userPieces[0] != "" && userPieces[1] != ""
	if validUser {
		userGame = userPieces[0]
	}

	for _, topic := range topics {
		topicPieces := strings.Split(topic, "/")
		if len(topicPieces) < 3 || topicPieces[1] == "" {
			return userIDResultTopicWithoutGame, userGame, ""
		}
		topicGame = topicPieces[1]
		if !validUser {
			return userIDResultUserWithoutGame, "", topicGame
		}
		if userGame != topicGame {
			return userIDResultGameMismatch, userGame, topicGame
		}
	}

	return userIDResultMatch, userGame, topicGame
}

func (check *UserIDCheck) firstOccurrence(key string) (first, limitReached bool) {
	check.mu.Lock()
	defer check.mu.Unlock()

	if _, ok := check.logged[key]; ok || len(check.logged) >= maxLoggedUserIDCases {
		return false, false
	}
	check.logged[key] = struct{}{}
	return true, len(check.logged) == maxLoggedUserIDCases
}

func userIDAllowed(app *App, c echo.Context, userID string, topics ...string) bool {
	check := app.UserIDCheck
	if check.Mode == userIDCheckModeOff {
		return true
	}

	route, _ := c.Get("route").(string)
	result, userGame, topicGame := checkUserID(userID, topics)
	UserIDCheckTotal.WithLabelValues(result, route).Inc()
	if result == userIDResultMatch {
		return true
	}

	first, limitReached := check.firstOccurrence(fmt.Sprintf("%s %s %.64q %.64q", result, route, userGame, topicGame))
	if first {
		request := c.Request()
		logger.Logger.Warningf(
			"userid check found a mismatch: mode=%s result=%s route=%s userid_game=%.64q userid_parts=%d topic_game=%.64q host=%.256q user_agent=%.256q",
			check.Mode, result, route, userGame, len(strings.Split(userID, ":")), topicGame, request.Host(), request.UserAgent())
	}
	if limitReached {
		logger.Logger.Warningf("userid check logged %d distinct mismatches and logs no more", maxLoggedUserIDCases)
	}

	return check.Mode != userIDCheckModeEnforce
}
