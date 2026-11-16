import { Box, Chip, IconButton, Table, TableBody, TableContainer, TableHead, TableRow, Typography } from "@mui/material";
import { useEffect, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import { getGroupList } from "../../../../api/api.ts";
import { adminDeletePlan, adminListPlans, PlanDto } from "../../../../api/billing.ts";
import { useAppDispatch } from "../../../../redux/hooks.ts";
import { confirmOperation } from "../../../../redux/thunks/dialog.ts";
import { formatBRL } from "../../../../util/money.ts";
import { NoWrapCell, SecondaryButton, StyledTableContainerPaper } from "../../../Common/StyledComponents.tsx";
import Add from "../../../Icons/Add.tsx";
import Delete from "../../../Icons/Delete.tsx";
import { SettingSection } from "../Settings.tsx";
import PlanDialog, { GroupOption } from "./PlanDialog.tsx";

/** Lists the plans on sale and lets the administrator create, edit and remove them. */
const GroupProducts = () => {
  const { t } = useTranslation("dashboard");
  const dispatch = useAppDispatch();
  const [plans, setPlans] = useState<PlanDto[]>([]);
  const [groups, setGroups] = useState<GroupOption[]>([]);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState<PlanDto | undefined>(undefined);
  const [dialogOpen, setDialogOpen] = useState(false);

  const groupNames = useMemo(() => new Map(groups.map((g) => [g.id, g.name])), [groups]);

  const refresh = () => {
    setLoading(true);
    dispatch(adminListPlans())
      .then((res) => setPlans(res))
      .finally(() => setLoading(false));
  };

  useEffect(() => {
    refresh();
    dispatch(getGroupList({ page: 1, page_size: 1000, order_by: "id", order_direction: "asc" })).then((res) =>
      setGroups(res.groups.map((g) => ({ id: g.id, name: g.name }))),
    );
  }, []);

  const onAdd = () => {
    setEditing(undefined);
    setDialogOpen(true);
  };

  const onEdit = (plan: PlanDto) => () => {
    setEditing(plan);
    setDialogOpen(true);
  };

  const onDelete = (plan: PlanDto) => (e: React.MouseEvent) => {
    e.stopPropagation();
    dispatch(confirmOperation(t("billing.deletePlanConfirm", { name: plan.name }))).then(() => {
      dispatch(adminDeletePlan(plan.id as number)).then(refresh);
    });
  };

  return (
    <SettingSection>
      <Typography variant="h6" gutterBottom>
        {t("billing.plans")}
      </Typography>
      <PlanDialog
        open={dialogOpen}
        plan={editing}
        groups={groups}
        onClose={() => setDialogOpen(false)}
        onSaved={refresh}
      />
      <Box sx={{ mb: 1 }}>
        <SecondaryButton variant="contained" startIcon={<Add />} onClick={onAdd}>
          {t("billing.addPlan")}
        </SecondaryButton>
      </Box>
      <TableContainer component={StyledTableContainerPaper}>
        <Table sx={{ width: "100%" }} size="small">
          <TableHead>
            <TableRow>
              <NoWrapCell>{t("billing.planName")}</NoWrapCell>
              <NoWrapCell>{t("billing.planGroup")}</NoWrapCell>
              <NoWrapCell>{t("billing.periods")}</NoWrapCell>
              <NoWrapCell>{t("billing.status")}</NoWrapCell>
              <NoWrapCell align="right" />
            </TableRow>
          </TableHead>
          <TableBody>
            {plans.map((plan) => (
              <TableRow key={plan.id} hover sx={{ cursor: "pointer" }} onClick={onEdit(plan)}>
                <NoWrapCell>{plan.name}</NoWrapCell>
                <NoWrapCell>{groupNames.get(plan.group_id) ?? plan.group_id}</NoWrapCell>
                <NoWrapCell>
                  {plan.periods.map((p) => `${p.months}m · ${formatBRL(p.price_cents)}`).join("  |  ")}
                </NoWrapCell>
                <NoWrapCell>
                  <Chip
                    size="small"
                    color={plan.is_active ? "success" : "default"}
                    label={plan.is_active ? t("billing.planActive") : t("billing.planInactive")}
                  />
                </NoWrapCell>
                <NoWrapCell align="right">
                  <IconButton size="small" aria-label={t("billing.delete")} onClick={onDelete(plan)}>
                    <Delete />
                  </IconButton>
                </NoWrapCell>
              </TableRow>
            ))}
            {!loading && plans.length === 0 && (
              <TableRow>
                <NoWrapCell colSpan={5} align="center">
                  {t("billing.noPlans")}
                </NoWrapCell>
              </TableRow>
            )}
          </TableBody>
        </Table>
      </TableContainer>
    </SettingSection>
  );
};

export default GroupProducts;
