package ast

import (
	"testing"

	"github.com/alecthomas/assert/v2"
)

func TestDate_String(t *testing.T) {
	t.Run("ValidDate", func(t *testing.T) {
		date, err := NewDate("2024-12-17")
		assert.NoError(t, err)
		assert.Equal(t, "2024-12-17", date.String())
	})

	t.Run("NilDate", func(t *testing.T) {
		var date *Date
		assert.Equal(t, "", date.String())
	})

	t.Run("ZeroDate", func(t *testing.T) {
		// Go's zero time is 0001-01-01, which is a valid Beancount date
		date := &Date{}
		assert.Equal(t, "0001-01-01", date.String())
	})
}
