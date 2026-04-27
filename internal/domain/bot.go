package domain

import "fmt"

type BotType string

const (
	BotTypeNormal BotType = "normal"
	BotTypeFast   BotType = "fast"
)

func ParseBotType(raw string) (BotType, error) {
	switch raw {
	case "", string(BotTypeNormal):
		return BotTypeNormal, nil
	case string(BotTypeFast):
		return BotTypeFast, nil
	default:
		return "", fmt.Errorf("domain: unsupported bot type %q", raw)
	}
}
