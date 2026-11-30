package intent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTextMatchable(t *testing.T) {
	for _, s := range []string{
		"Paris", "Rome.", "3.14", "1,000", "A well-known fact", "O'Brien", "What's new?", "Paris (France)", "$500", "Yahoo!",
	} {
		assert.True(t, TextMatchable(s), s)
	}
	for _, s := range []string{
		"-2", "−2", "x+1", "x-1", "x - y", "x²", "½", "$x^2$", `\frac{a}{b}`, "a/b", "5!", "n!", "f(x)", "f'", ".5", "50%", "|x|", "a = b",
	} {
		assert.False(t, TextMatchable(s), s)
	}
}

func TestRules_NeverSelectsAnOptionByTextWhenSymbolsMatter(t *testing.T) {
	cases := []struct {
		said    string
		options []Option
		want    string // "" means no option is selected
	}{
		{"2", []Option{{"A", "-2"}, {"B", "3"}}, ""},
		{"-2", []Option{{"A", "2"}, {"B", "3"}}, ""},
		{"x 1", []Option{{"A", "x+1"}, {"B", "x-1"}}, ""},
		{"2", []Option{{"A", "-2"}, {"B", "2"}}, "B"},
		{"option A", []Option{{"A", "-2"}, {"B", "3"}}, "A"},
		{"paris.", []Option{{"A", "Paris"}, {"B", "Rome"}}, "A"},
	}
	for _, tc := range cases {
		got, err := Rules{}.Classify(context.Background(), Input{Transcript: tc.said, Options: tc.options})
		require.NoError(t, err)
		assert.Equal(t, tc.want, got.OptionKey, "%q with %v", tc.said, tc.options)
	}
}
