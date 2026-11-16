import { LoadingButton } from "@mui/lab";
import {
  Button,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControlLabel,
  IconButton,
  MenuItem,
  Stack,
  Switch,
} from "@mui/material";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { adminUpsertPlan, PlanDto } from "../../../../api/billing.ts";
import { useAppDispatch } from "../../../../redux/hooks.ts";
import { centsToReaisInput, parseReaisToCents } from "../../../../util/money.ts";
import { DenseFilledTextField, SecondaryButton } from "../../../Common/StyledComponents.tsx";
import Add from "../../../Icons/Add.tsx";
import Delete from "../../../Icons/Delete.tsx";

export interface GroupOption {
  id: number;
  name: string;
}

export interface PlanDialogProps {
  open: boolean;
  plan?: PlanDto;
  groups: GroupOption[];
  onClose: () => void;
  onSaved: () => void;
}

interface PeriodForm {
  id?: number;
  months: string;
  price: string;
  is_active: boolean;
}

const emptyPeriod = (): PeriodForm => ({ months: "1", price: "", is_active: true });

const PlanDialog = ({ open, plan, groups, onClose, onSaved }: PlanDialogProps) => {
  const { t } = useTranslation("dashboard");
  const dispatch = useAppDispatch();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [groupId, setGroupId] = useState<number | "">("");
  const [isActive, setIsActive] = useState(true);
  const [sortOrder, setSortOrder] = useState("0");
  const [periods, setPeriods] = useState<PeriodForm[]>([emptyPeriod()]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!open) {
      return;
    }
    setError("");
    setName(plan?.name ?? "");
    setDescription(plan?.description ?? "");
    setGroupId(plan?.group_id ?? "");
    setIsActive(plan?.is_active ?? true);
    setSortOrder(String(plan?.sort_order ?? 0));
    setPeriods(
      plan && plan.periods.length > 0
        ? plan.periods.map((p) => ({
            id: p.id,
            months: String(p.months),
            price: centsToReaisInput(p.price_cents),
            is_active: p.is_active,
          }))
        : [emptyPeriod()],
    );
  }, [open, plan]);

  const updatePeriod = (index: number, patch: Partial<PeriodForm>) =>
    setPeriods((list) => list.map((p, i) => (i === index ? { ...p, ...patch } : p)));

  const onSave = () => {
    if (name.trim() === "" || groupId === "") {
      setError(t("billing.planInvalid"));
      return;
    }
    const parsed = [];
    for (const p of periods) {
      const months = parseInt(p.months, 10);
      const cents = parseReaisToCents(p.price);
      if (!Number.isInteger(months) || months < 1 || months > 120 || Number.isNaN(cents)) {
        setError(t("billing.periodInvalid"));
        return;
      }
      parsed.push({ id: p.id, months, price_cents: cents, is_active: p.is_active });
    }

    setError("");
    setSaving(true);
    dispatch(
      adminUpsertPlan({
        id: plan?.id,
        name: name.trim(),
        description,
        group_id: groupId,
        is_active: isActive,
        sort_order: parseInt(sortOrder, 10) || 0,
        periods: parsed,
      }),
    )
      .then(() => {
        onSaved();
        onClose();
      })
      .finally(() => setSaving(false));
  };

  return (
    <Dialog open={open} onClose={onClose} fullWidth maxWidth="sm">
      <DialogTitle>{plan?.id ? t("billing.editPlan") : t("billing.addPlan")}</DialogTitle>
      <DialogContent>
        <Stack spacing={2} sx={{ mt: 1 }}>
          <DenseFilledTextField label={t("billing.planName")} value={name} onChange={(e) => setName(e.target.value)} />
          <DenseFilledTextField
            label={t("billing.planDescription")}
            value={description}
            multiline
            minRows={2}
            onChange={(e) => setDescription(e.target.value)}
          />
          <DenseFilledTextField
            select
            label={t("billing.planGroup")}
            helperText={t("billing.planGroupDes")}
            value={groupId}
            onChange={(e) => setGroupId(Number(e.target.value))}
          >
            {groups.map((g) => (
              <MenuItem key={g.id} value={g.id}>
                {g.name}
              </MenuItem>
            ))}
          </DenseFilledTextField>
          <Stack direction="row" spacing={2} alignItems="center">
            <DenseFilledTextField
              type="number"
              label={t("billing.sortOrder")}
              value={sortOrder}
              onChange={(e) => setSortOrder(e.target.value)}
              sx={{ width: 140 }}
            />
            <FormControlLabel
              control={<Switch checked={isActive} onChange={(e) => setIsActive(e.target.checked)} />}
              label={t("billing.planActive")}
            />
          </Stack>

          <strong>{t("billing.periods")}</strong>
          {periods.map((p, i) => (
            <Stack key={p.id ?? `new-${i}`} direction="row" spacing={1} alignItems="center">
              <DenseFilledTextField
                type="number"
                label={t("billing.months")}
                value={p.months}
                slotProps={{ htmlInput: { min: 1, max: 120 } }}
                onChange={(e) => updatePeriod(i, { months: e.target.value })}
                sx={{ width: 120 }}
              />
              <DenseFilledTextField
                label={t("billing.priceReais")}
                value={p.price}
                placeholder="19,90"
                onChange={(e) => updatePeriod(i, { price: e.target.value })}
                sx={{ flexGrow: 1 }}
              />
              <FormControlLabel
                control={<Switch checked={p.is_active} onChange={(e) => updatePeriod(i, { is_active: e.target.checked })} />}
                label={t("billing.planActive")}
              />
              <IconButton
                aria-label={t("billing.removePeriod")}
                disabled={periods.length === 1}
                onClick={() => setPeriods((list) => list.filter((_, idx) => idx !== i))}
              >
                <Delete />
              </IconButton>
            </Stack>
          ))}
          <SecondaryButton
            variant="contained"
            startIcon={<Add />}
            onClick={() => setPeriods((list) => [...list, emptyPeriod()])}
            sx={{ alignSelf: "flex-start" }}
          >
            {t("billing.addPeriod")}
          </SecondaryButton>
          {error && <Stack sx={{ color: "error.main" }}>{error}</Stack>}
        </Stack>
      </DialogContent>
      <DialogActions>
        <Button onClick={onClose} disabled={saving}>
          {t("billing.cancel")}
        </Button>
        <LoadingButton variant="contained" loading={saving} onClick={onSave}>
          {t("billing.save")}
        </LoadingButton>
      </DialogActions>
    </Dialog>
  );
};

export default PlanDialog;
