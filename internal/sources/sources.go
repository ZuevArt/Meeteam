package sources

import (
	"meeteam/internal/adapters/codenrock"
	"meeteam/internal/adapters/devfolio"
	"meeteam/internal/adapters/devpost"
	"meeteam/internal/adapters/hackathonradar"
	"meeteam/internal/adapters/hackathonspro"
	"meeteam/internal/adapters/hackathonsrus"
	"meeteam/internal/adapters/hacklist"
	"meeteam/internal/adapters/kaggle"
	"meeteam/internal/importer"
	"os"
	"strconv"
	"strings"
	"time"
)

func All() []importer.Adapter {
	hackathonsRusAdapter := hackathonsrus.New(hackathonsrus.Config{
		Concurrency: envInt("IMPORT_CONCURRENCY", 2),
		MinDelay:    time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	codenrockAdapter := codenrock.New(codenrock.Config{
		ChromePath: envOr("CHROME_BIN", ""),
		Timeout:    time.Duration(envInt("CODENROCK_TIMEOUT_SECONDS", 110)) * time.Second,
	})
	hackathonsProAdapter := hackathonspro.New(hackathonspro.Config{
		Concurrency: envInt("IMPORT_CONCURRENCY", 2),
		MinDelay:    time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	hackathonRadarAdapter := hackathonradar.New(hackathonradar.Config{
		ChromePath: envOr("CHROME_BIN", ""),
		MinDelay:   time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	hackListAdapter := hacklist.New(hacklist.Config{
		Concurrency: envInt("IMPORT_CONCURRENCY", 2),
		MinDelay:    time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	devpostAdapter := devpost.New(devpost.Config{
		MinDelay: time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	devfolioAdapter := devfolio.New(devfolio.Config{
		MinDelay: time.Duration(envInt("IMPORT_DELAY_MS", 250)) * time.Millisecond,
	})
	kaggleAdapter := kaggle.New(kaggle.Config{ChromePath: envOr("CHROME_BIN", ""), Timeout: time.Duration(envInt("KAGGLE_TIMEOUT_SECONDS", 110)) * time.Second})
	adapterOrder := []importer.Adapter{kaggleAdapter, hackathonsRusAdapter, codenrockAdapter, hackathonsProAdapter, hackathonRadarAdapter, hackListAdapter, devpostAdapter, devfolioAdapter}
	return adapterOrder
}
func envOr(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envInt(name string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func envBool(name string, fallback bool) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}
	return parsed
}
