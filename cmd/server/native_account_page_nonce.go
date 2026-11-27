package main

import "kelin-go/internal/legacy"

// This is the existing pure-Go Random.Next(5000, 99999) implementation.
func nativeAccountPageNonce() (int, error) {
	random, err := legacy.NewDefaultFrameworkRandom(legacy.EnvironmentTickCount)
	if err != nil {
		return 0, err
	}
	return random.LoginNonce(), nil
}
