package enum

import (
	"maps"
	"slices"

	"github.com/lihongsheng/payment-sdk/enum/channel"
)

func ChannelCodes() []string {
	codes := make([]string, 0, len(channel.Channel_name))
	for _, id := range slices.Sorted(maps.Keys(channel.Channel_name)) {
		if id > 0 {
			codes = append(codes, channel.Channel_name[id])
		}
	}
	return codes
}
