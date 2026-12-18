import Box from "@mui/material/Box";
import Container from "@mui/material/Container";
import Divider from "@mui/material/Divider";
import Link from "@mui/material/Link";
import Stack from "@mui/material/Stack";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";

const COLUMNS: { title: string; links: { label: string; href: string; external?: boolean }[] }[] = [
  {
    title: "Покупателям",
    links: [
      { label: "Каталог", href: "/" },
      { label: "Поиск", href: "/search" },
      { label: "Корзина", href: "/cart" },
      { label: "Заказы", href: "/orders" },
    ],
  },
  {
    title: "Акции",
    links: [
      { label: "Скидки дня", href: "/sale" },
      { label: "Premium", href: "/premium" },
      { label: "Избранное", href: "/favorites" },
      { label: "Сравнение", href: "/compare" },
    ],
  },
  {
    title: "Аккаунт",
    links: [
      { label: "Войти", href: "/login" },
      { label: "Админка", href: "/admin" },
    ],
  },
  {
    title: "Наблюдаемость",
    links: [
      { label: "Grafana", href: "http://localhost:3001", external: true },
      { label: "Jaeger", href: "http://localhost:16686", external: true },
      { label: "Prometheus", href: "http://localhost:9091", external: true },
      { label: "REST API", href: "http://localhost:8090/api/v1/products", external: true },
    ],
  },
];

export function AppFooter() {
  return (
    <Box
  component="footer"
  sx={{ bgcolor: "background.paper", borderTop: 1, borderColor: "divider", mt: 6, pb: { xs: 7, md: 0 } }}
>
      <Container maxWidth="lg" sx={{ py: 5 }}>
        <Stack direction={{ xs: "column", sm: "row" }} spacing={4} sx={{ justifyContent: "space-between" }}>
          <Box sx={{ maxWidth: 280 }}>
            <Typography variant="h6" sx={{ fontWeight: 900, color: "primary.main" }}>
              Hypermarket
            </Typography>
            <Typography variant="body2" color="text.secondary" sx={{ mt: 1 }}>
              Учебный маркетплейс: Go-микросервисы, gRPC, сага чекаута, Kafka и
              полноценная витрина. Все товары и цены — демонстрационные.
            </Typography>
          </Box>
          {COLUMNS.map((col) => (
            <Box key={col.title}>
              <Typography variant="subtitle2" sx={{ fontWeight: 700, mb: 1 }}>
                {col.title}
              </Typography>
              <Stack spacing={0.5}>
                {col.links.map((l) => (
                  <Link
                    key={l.label}
                    component={l.external ? "a" : NextLink}
                    {...(l.external ? { href: l.href, target: "_blank" } : { href: l.href })}
                    underline="hover"
                    variant="body2"
                    color="text.secondary"
                  >
                    {l.label}
                  </Link>
                ))}
              </Stack>
            </Box>
          ))}
        </Stack>
        <Divider sx={{ my: 3 }} />
        <Typography variant="caption" color="text.secondary">
          © 2026 Hypermarket — учебный проект, вдохновлённый публичными материалами
          Ozon Tech. Не является настоящим магазином.
        </Typography>
      </Container>
    </Box>
  );
}
