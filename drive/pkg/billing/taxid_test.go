package billing

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNormalizeTaxID(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{"cpf com pontuacao", "529.982.247-25", "52998224725", true},
		{"cpf so numeros", "52998224725", "52998224725", true},
		{"cpf digito errado", "529.982.247-24", "", false},
		{"cpf repetido", "111.111.111-11", "", false},
		{"cnpj com pontuacao", "11.222.333/0001-81", "11222333000181", true},
		{"cnpj digito errado", "11.222.333/0001-82", "", false},
		{"cnpj repetido", "00.000.000/0000-00", "", false},
		{"vazio", "", "", false},
		{"tamanho errado", "1234567", "", false},
		{"com espacos nas pontas", " 529.982.247-25 ", "52998224725", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NormalizeTaxID(tt.in)
			require.Equal(t, tt.wantOK, ok)
			require.Equal(t, tt.want, got)
		})
	}
}
