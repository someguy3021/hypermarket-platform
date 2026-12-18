"use client";

// Hero promo carousel (phase G): auto-advancing brand slides linking into
// the catalog / sale landing. MUI Paper stack — no external carousel lib.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import NextLink from "next/link";
import { useEffect, useState } from "react";

const SLIDES = [
  {
    title: "Скидки дня до 25%",
    text: "Процессоры, материнские платы и видеокарты — успей до полуночи.",
    cta: "Смотреть скидки",
    href: "/sale",
    from: "#005bff",
    to: "#003ecc",
  },
  {
    title: "Товары для ванной",
    text: "Коврики AquaStep и WoodLook — комфорт в каждую ванную.",
    cta: "В раздел",
    href: "/search?q=коврики",
    from: "#0caf60",
    to: "#0a8a4b",
  },
  {
    title: "Собери ПК мечты",
    text: "Совместимые комплектующие с гарантией совместимости.",
    cta: "Подобрать сборку",
    href: "/search?category_id=Komplektuyushchie%20PK",
    from: "#7b2ff7",
    to: "#5a1ecb",
  },
];

export function PromoCarousel() {
  const [active, setActive] = useState(0);

  useEffect(() => {
    const t = setInterval(() => setActive((a) => (a + 1) % SLIDES.length), 5000);
    return () => clearInterval(t);
  }, []);

  const activeSlide = SLIDES[active];

  return (
    <Box sx={{ position: "relative", mb: 3 }}>
      <Paper
        elevation={0}
        sx={{
          borderRadius: 4,
          p: { xs: 3, md: 5 },
          background: `linear-gradient(120deg, ${activeSlide.from}, ${activeSlide.to})`,
          color: "#fff",
          // Fixed height: slides must not jump when a text wraps to two
          // lines while others stay on one.
          height: { xs: 172, md: 208 },
          overflow: "hidden",
          display: "flex",
          flexDirection: "column",
          justifyContent: "center",
          gap: 1,
        }}
      >
        <Typography variant="h4" sx={{ fontWeight: 900, letterSpacing: -0.5 }}>
          {activeSlide.title}
        </Typography>
        <Typography
          variant="body1"
          sx={{
            opacity: 0.9,
            maxWidth: 520,
            display: "-webkit-box",
            WebkitLineClamp: 2,
            WebkitBoxOrient: "vertical",
            overflow: "hidden",
          }}
        >
          {activeSlide.text}
        </Typography>
        <Button
          component={NextLink}
          href={activeSlide.href}
          variant="contained"
          sx={{
            mt: 1,
            alignSelf: "flex-start",
            // The button stays white in both themes, so the label needs a
            // fixed dark ink — text.primary flips light in the dark theme
            // and turns white-on-white.
            bgcolor: "rgba(255,255,255,0.92)",
            color: "#0f172a",
            "&:hover": { bgcolor: "#fff", color: "#0f172a" },
          }}
        >
          {activeSlide.cta}
        </Button>
      </Paper>
      <Box sx={{ position: "absolute", bottom: 12, right: 16, display: "flex", gap: 0.75 }}>
        {SLIDES.map((slide) => {
          const isActive = slide.title === SLIDES[active]?.title;
          return (
            <Box
              key={slide.title}
              onClick={() => setActive(SLIDES.findIndex((s2) => s2.title === slide.title))}
              sx={{
                width: 10,
                height: 10,
                borderRadius: "50%",
                bgcolor: isActive ? "#fff" : "rgba(255,255,255,0.45)",
                cursor: "pointer",
              }}
            />
          );
        })}
      </Box>
    </Box>
  );
}
