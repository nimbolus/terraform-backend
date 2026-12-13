package server

import (
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestGetLockerRedisExpiry(t *testing.T) {
	viper.AutomaticEnv()
	t.Setenv("LOCK_BACKEND", "redis")

	for expiry, valid := range map[string]bool{
		"":     true, // default
		"0":    true,
		"24h":  true,
		"12":   false, // no unit
		"1d":   false,
		"-1h":  false,
		"10us": false,
	} {
		t.Setenv("LOCK_REDIS_EXPIRY", expiry)

		_, err := GetLocker()
		if valid {
			require.NoError(t, err, expiry)
		} else {
			require.ErrorContains(t, err, "LOCK_REDIS_EXPIRY", expiry)
		}
	}
}
