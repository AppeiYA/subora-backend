package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func returnEnvNotFoundError(variable string) error {
	return fmt.Errorf("environment variable %s is required but not set", variable)
}

func returnEnvInvalidError(variable, expectedType string) error {
	return fmt.Errorf("environment variable %s is set but is not a valid %s", variable, expectedType)
}

func getEnv(variable, defaultValue string) string {
	if val, ok := os.LookupEnv(variable); ok {
		return val
	}
	return defaultValue
}

func requireEnv(variable string) (string, error) {
	if val, ok := os.LookupEnv(variable); ok {
		return val, nil
	}
	return "", returnEnvNotFoundError(variable)
}

func getIntEnv(variable string, defaultValue int) (int, error) {
	val, ok := os.LookupEnv(variable)
	if !ok {
		return defaultValue, nil
	}
	intVal, err := strconv.Atoi(val)
	if err != nil {
		return 0, returnEnvInvalidError(variable, "int")
	}
	return intVal, nil
}

func getTimeDurationEnv(variable string, defaultValue time.Duration) (time.Duration, error) {
	val, ok := os.LookupEnv(variable)
	if !ok {
		return defaultValue, nil
	}
	durationVal, err := time.ParseDuration(val)
	if err != nil {
		return 0, returnEnvInvalidError(variable, "duration")
	}
	return durationVal, nil
}

func getBoolEnv(variable string, defaultValue bool) (bool, error) {
	val, ok := os.LookupEnv(variable)
	if !ok {
		return defaultValue, nil
	}
	boolVal, err := strconv.ParseBool(val)
	if err != nil {
		return false, returnEnvInvalidError(variable, "bool")
	}
	return boolVal, nil
}

func validateCACert(certPath string) error {
	if certPath == "" {
		return fmt.Errorf("CA certificate path is empty")
	}

	if !strings.HasPrefix(certPath, "/") {
		return fmt.Errorf("CA certificate path must be an absolute path")
	}

	return nil
}
