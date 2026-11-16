package billingsvc

import (
	"errors"
	"testing"
	"time"

	"github.com/cloudreve/Cloudreve/v4/ent"
	"github.com/cloudreve/Cloudreve/v4/pkg/billing"
	"github.com/cloudreve/Cloudreve/v4/pkg/serializer"
	"github.com/stretchr/testify/require"
)

func TestMaskTaxID(t *testing.T) {
	require.Equal(t, "", maskTaxID(""))
	require.Equal(t, "********725", maskTaxID("52998224725"))
	require.Equal(t, "***********181", maskTaxID("11222333000181"))
	require.Equal(t, "***", maskTaxID("123"), "curto demais para mostrar algo")
}

func TestBuildMeWithoutPlan(t *testing.T) {
	me := buildMe(&ent.User{TaxID: "52998224725"}, nil, "Gratuito", 5)
	require.Nil(t, me.Plan)
	require.Nil(t, me.ExpiresAt)
	require.Nil(t, me.GraceEndsAt)
	require.Equal(t, "Gratuito", me.GroupName)
	require.Equal(t, "********725", me.TaxID, "CPF nunca sai inteiro")
}

func TestBuildMeWithPlan(t *testing.T) {
	planID := 7
	exp := time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)
	me := buildMe(&ent.User{PlanID: &planID, PlanExpiresAt: &exp}, &ent.Plan{ID: 7, Name: "Pro", GroupID: 3}, "Pro", 5)

	require.NotNil(t, me.Plan)
	require.Equal(t, 7, me.Plan.ID)
	require.Equal(t, "Pro", me.Plan.Name)
	require.Equal(t, exp, *me.ExpiresAt)
	require.Equal(t, exp.AddDate(0, 0, 5), *me.GraceEndsAt)
}

func TestMapBillingError(t *testing.T) {
	var appErr serializer.AppError

	err := mapBillingError(billing.ErrInvalidTaxID)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeParamErr, appErr.Code)

	err = mapBillingError(billing.ErrPlanUnavailable)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeNotFound, appErr.Code)

	other := errors.New("db down")
	err = mapBillingError(other)
	require.True(t, errors.As(err, &appErr))
	require.Equal(t, serializer.CodeInternalSetting, appErr.Code, "erro inesperado vira erro interno, sem vazar detalhe")
	require.NotContains(t, appErr.Msg, "db down")
}
