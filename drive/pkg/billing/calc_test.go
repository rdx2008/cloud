package billing

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func day(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestProrationCredit(t *testing.T) {
	tests := []struct {
		name       string
		paid       int64
		start, end time.Time
		now        time.Time
		want       int64
	}{
		{"10 de 30 dias restantes", 10000, day(2027, 1, 1), day(2027, 1, 31), day(2027, 1, 21), 3333},
		{"periodo inteiro restante", 10000, day(2027, 1, 1), day(2027, 1, 31), day(2027, 1, 1), 10000},
		{"antes do inicio nunca passa do valor pago", 10000, day(2027, 1, 10), day(2027, 2, 9), day(2027, 1, 1), 10000},
		{"depois do fim", 10000, day(2027, 1, 1), day(2027, 1, 31), day(2027, 2, 5), 0},
		{"exatamente no fim", 10000, day(2027, 1, 1), day(2027, 1, 31), day(2027, 1, 31), 0},
		{"periodo invalido", 10000, day(2027, 1, 31), day(2027, 1, 1), day(2027, 1, 15), 0},
		{"nada pago", 0, day(2027, 1, 1), day(2027, 1, 31), day(2027, 1, 15), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, ProrationCredit(tt.paid, tt.start, tt.end, tt.now))
		})
	}
}

func TestChargeAfterCredit(t *testing.T) {
	charge, free := ChargeAfterCredit(5000, 5000, 500)
	require.Equal(t, int64(0), charge)
	require.True(t, free)

	charge, free = ChargeAfterCredit(5000, 9000, 500)
	require.Equal(t, int64(0), charge)
	require.True(t, free)

	charge, free = ChargeAfterCredit(5000, 4800, 500)
	require.Equal(t, int64(500), charge, "resto abaixo do minimo cobra o minimo")
	require.False(t, free)

	charge, free = ChargeAfterCredit(5000, 4500, 500)
	require.Equal(t, int64(500), charge)
	require.False(t, free)

	charge, free = ChargeAfterCredit(5000, 0, 500)
	require.Equal(t, int64(5000), charge)
	require.False(t, free)

	charge, free = ChargeAfterCredit(5000, 1000, 500)
	require.Equal(t, int64(4000), charge)
	require.False(t, free)
}

func TestAddMonths(t *testing.T) {
	require.Equal(t, day(2027, 2, 28), AddMonths(day(2027, 1, 31), 1))
	require.Equal(t, day(2028, 2, 29), AddMonths(day(2028, 1, 31), 1))
	require.Equal(t, day(2027, 7, 15), AddMonths(day(2027, 1, 15), 6))
	require.Equal(t, day(2028, 1, 31), AddMonths(day(2027, 1, 31), 12))
	require.Equal(t, day(2027, 11, 30), AddMonths(day(2027, 12, 31), -1))
	require.Equal(t, day(2027, 3, 31), AddMonths(day(2027, 1, 31), 2))
}

func TestNextExpiry(t *testing.T) {
	now := day(2027, 3, 1)
	future := day(2027, 3, 11)
	past := day(2027, 2, 1)

	require.Equal(t, day(2027, 4, 11), NextExpiry(&future, now, 1), "plano ativo soma ao vencimento")
	require.Equal(t, day(2027, 4, 1), NextExpiry(&past, now, 1), "vencido conta a partir de agora")
	require.Equal(t, day(2027, 4, 1), NextExpiry(nil, now, 1), "sem vencimento conta a partir de agora")
}
