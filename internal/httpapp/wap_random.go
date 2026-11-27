package httpapp

import (
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (f LegacyFlow) newDefaultRandom() (*legacy.FrameworkRandom, error) {
	tick := f.TickCount
	if tick == nil {
		tick = legacy.EnvironmentTickCount
	}
	return legacy.NewDefaultFrameworkRandom(tick)
}

func (f LegacyFlow) newWAPRandom() (auth.WAPChromeRandom, error) {
	random, err := f.newDefaultRandom()
	if err != nil {
		return nil, err
	}
	return random, nil
}
