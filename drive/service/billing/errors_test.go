package billingsvc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/cloudreve/Cloudreve/v4/pkg/payment"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/stretchr/testify/require"
)

func TestMapBillingErrorNewCases(t *testing.T) {
	var appErr serializer.AppError

	err := mapBillingError(billing.ErrInvalidPhone)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeParamErr, appErr.Code)

	err = mapBillingError(billing.ErrAdminUser)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeNoPermissionErr, appErr.Code)

	err = mapBillingError(fmt.Errorf("failed to create customer: %w", &payment.RejectedError{Message: "O telefone informado é inválido"}))
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeParamErr, appErr.Code)
	require.Equal(t, "O telefone informado é inválido", appErr.Msg, "o motivo do provedor chega ao cliente")
}

func TestQuoteResponseCarriesForfeitedCredit(t *testing.T) {
	res := newQuoteResponse(&billing.Quote{PriceCents: 3000, CreditCents: 3000, Free: true, ForfeitedCents: 333, Kind: "change"})
	require.Equal(t, int64(333), res.ForfeitedCents)
	require.True(t, res.Free)
	require.Equal(t, "change", res.Kind)
}
