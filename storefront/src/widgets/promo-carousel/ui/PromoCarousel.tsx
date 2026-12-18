"use client";

// Hero promo carousel (phase G): auto-advancing brand slides linking into
// the catalog / sale landing. MUI Paper stack — no external carousel lib.
import Box from "@mui/material/Box";
import Button from "@mui/material/Button";
import Paper from "@mui/material/Paper";
import Typography from "@mui/material/Typography";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";

// A merchant-bought carousel slot (S7 self-serve banner).
export type BannerSlide = {
  id: string;
  title: string;
  subtitle?: string;
  cta_href: string;
  color_from: string;
  color_to: string;
};

type Slide = {
  title: string;
  text: string;
  cta: string;
  href: string;
  from?: string;
  to?: string;
  bannerId?: string;
};

const SLIDES: Slide[] = [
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

const FALLBACK = {
  from: "#005bff",
  to: "#003ecc",
  cta: "Открыть",
};

export function PromoCarousel({ banners = [] }: { banners?: BannerSlide[] }) {
  const [active, setActive] = useState(0);
  const router = useRouter();

  // Static brand slides first, merchant banners after (S7).
  const slides: Slide[] = [
    ...SLIDES,
    ...banners.map((b) => ({
      title: b.title,
      text: b.subtitle ?? "",
      cta: FALLBACK.cta,
      href: b.cta_href,
      from: b.color_from,
      to: b.color_to,
      bannerId: b.id,
    })),
  ];

  useEffect(() => {
    const t = setInterval(() => setActive((a) => (a + 1) % slides.length), 5000);
    return () => clearInterval(t);
  }, [slides.length]);

  const activeSlide = slides[active] ?? SLIDES[0];

  // One banner CTA hit = one honest click counter increment (S7).
  async function followCta(href: string, bannerId?: string) {
    if (bannerId) {
      await fetch(`/api/v1/banners/${bannerId}/click`, { method: "POST" }).catch(() => undefined);
    }
    router.push(href);
  }

  return (
    <Box sx={{ position: "relative", mb: 3 }}>
      <Paper
        elevation={0}
        sx={{
          borderRadius: 4,
          p: { xs: 3, md: 5 },
          background: `linear-gradient(120deg, ${activeSlide.from ?? FALLBACK.from}, ${activeSlide.to ?? FALLBACK.to})`,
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
          onClick={() => void followCta(activeSlide.href, activeSlide.bannerId)}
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
        {slides.map((slide) => {
          const isActive = slide.title === slides[active]?.title;
          return (
            <Box
              key={slide.title}
              onClick={() => setActive(slides.findIndex((s2) => s2.title === slide.title))}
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
