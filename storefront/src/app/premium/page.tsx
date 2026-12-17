import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Card from "@mui/material/Card";
import CardContent from "@mui/material/CardContent";
import CheckIcon from "@mui/icons-material/Check";
import Typography from "@mui/material/Typography";
import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Premium — Hypermarket",
  robots: { index: true },
};

// Premium landing (phase G, light): the marketing surface. The billing
// behind it is out of the demo scope — the CTA explains that honestly.
const PERKS = [
  { title: "Бесплатная доставка", text: "Курьером и в пункты выдачи — без минимальной суммы." },
  { title: "Приоритет в продаже", text: "Доступ к акциям и распродажам на день раньше всех." },
  { title: "Повышенный кэшбэк", text: "Бонусами за каждый заказ вместо стандартных процентов." },
  { title: "Поддержка 24/7", text: "Приоритетная линия и чат с консультантом без очереди." },
];

export default function PremiumPage() {
  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 3, alignItems: "center", py: { xs: 2, md: 6 } }}>
      <Typography variant="h3" sx={{ fontWeight: 900, color: "primary.main" }}>
        Premium
      </Typography>
      <Typography variant="body1" color="text.secondary" sx={{ maxWidth: 520, textAlign: "center" }}>
        Подписка для тех, кто покупает часто: бесплатная доставка, ранний
        доступ к акциям и повышенный кэшбэк.
      </Typography>

      <Box
        sx={{
          display: "grid",
          gridTemplateColumns: { xs: "1fr", sm: "repeat(2, 1fr)" },
          gap: 2,
          width: "100%",
          maxWidth: 720,
        }}
      >
        {PERKS.map((p) => (
          <Card key={p.title} variant="outlined" sx={{ borderRadius: 3 }}>
            <CardContent>
              <Box sx={{ display: "flex", alignItems: "center", gap: 1 }}>
                <CheckIcon color="success" />
                <Typography variant="subtitle1" sx={{ fontWeight: 700 }}>
                  {p.title}
                </Typography>
              </Box>
              <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                {p.text}
              </Typography>
            </CardContent>
          </Card>
        ))}
      </Box>

      <Typography variant="caption" color="text.secondary" sx={{ maxWidth: 460, textAlign: "center" }}>
        Демо-страница: платежная интеграция за подписку выходит за рамки
        учебного проекта, кнопка ниже ведёт в каталог.
      </Typography>
      <Button variant="contained" size="large" href="/" sx={{ px: 6 }}>
        В каталог
      </Button>
    </Box>
  );
}
