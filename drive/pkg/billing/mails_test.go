package billing

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFormatBRL(t *testing.T) {
	tests := map[int64]string{
		0:         "R$ 0,00",
		5:         "R$ 0,05",
		500:       "R$ 5,00",
		1990:      "R$ 19,90",
		100000:    "R$ 1.000,00",
		123456789: "R$ 1.234.567,89",
	}
	for cents, want := range tests {
		require.Equal(t, want, formatBRL(cents), cents)
	}
}

func TestMailsEscapeUserControlledText(t *testing.T) {
	e := newEnv(t)
	subject, body := e.svc.invoiceMail(e.ctx, "<script>alert(1)</script>", "Plano <b>X</b>", 1990,
		time.Date(2027, 3, 8, 0, 0, 0, 0, time.UTC), "https://pay/1")

	require.NotEmpty(t, subject)
	require.False(t, strings.Contains(body, "<script>"), "apelido do usuário não pode virar HTML")
	require.False(t, strings.Contains(body, "<b>X</b>"))
	require.Contains(t, body, "https://pay/1")
	require.Contains(t, body, "08/03/2027")
}
