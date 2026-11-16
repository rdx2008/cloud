import { Box, Stack } from "@mui/material";
import { useContext } from "react";
import { SettingContext } from "../SettingWrapper.tsx";
import GroupProducts from "./GroupProducts.tsx";
import PaymentProviders from "./PaymentProviders.tsx";

/** Plans and payment provider settings. */
const VAS = () => {
  const { formRef } = useContext(SettingContext);

  return (
    <Box component={"form"} ref={formRef}>
      <Stack spacing={5}>
        <PaymentProviders />
        <GroupProducts />
      </Stack>
    </Box>
  );
};

export default VAS;
