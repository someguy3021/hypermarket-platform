import SearchOffIcon from "@mui/icons-material/SearchOff";
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";

export default function NotFound() {
  return (
    <Box
      sx={{
        textAlign: "center",
        py: { xs: 8, md: 14 },
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: 1,
      }}
    >
      <Typography variant="h2" sx={{ fontWeight: 900, color: "primary.main", letterSpacing: -2 }}>
        404
      </Typography>
      <Typography variant="h6">Страница не найдена</Typography>
      <Typography variant="body2" color="text.secondary" sx={{ maxWidth: 420 }}>
        Возможно, товар сняли с продажи или ссылка устарела.
      </Typography>
      <Box sx={{ display: "flex", gap: 1.5, mt: 3 }}>
        <Button component={NextLink} href="/" variant="contained">
          На главную
        </Button>
        <Button component={NextLink} href="/search" variant="outlined">
          В каталог
        </Button>
      </Box>
      <Box sx={{ mt: 4, color: "text.disabled" }}>
        <SearchOffIcon sx={{ fontSize: 72 }} />
      </Box>
    </Box>
  );
}
