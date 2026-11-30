package deepgram

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSplitText_DoesNotSplitDecimals(t *testing.T) {
	got := splitText("Use pi. It is about 3.14159 here", 24)
	assert.Equal(t, []string{"Use pi. It is about", "3.14159 here"}, got)
}
