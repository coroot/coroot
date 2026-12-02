package cache

import (
	"fmt"

	"github.com/coroot/coroot/timeseries"
	"github.com/coroot/coroot/utils"
)

const maxPartialLag = 5 * MinRefreshInterval

func (s *Status) UnavailableReason(cacheTo, from, to timeseries.Time) string {
	switch {
	case cacheTo.IsZero() || cacheTo.Before(from):
	case s.Error != "" && to.Sub(cacheTo) > maxPartialLag:
	default:
		return ""
	}
	switch {
	case s.Error != "":
		return s.Error
	case cacheTo.IsZero():
		return "no metrics have been received yet"
	}
	return fmt.Sprintf("metrics are %s behind", utils.FormatDuration(timeseries.Now().Sub(cacheTo), 1))
}
