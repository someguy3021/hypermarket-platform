"use client";

// Product gallery: the media service stores one artwork per SKU today, so
// the extra "angles" are hue-rotated variants of the same SVG — a visual
// placeholder until multi-shot uploads land in media.
import Box from "@mui/material/Box";
import Paper from "@mui/material/Paper";
import Image from "next/image";
import { useState } from "react";

const ANGLES = [
  { deg: 0, label: "Вид 1" },
  { deg: 28, label: "Вид 2" },
  { deg: -32, label: "Вид 3" },
  { deg: 64, label: "Вид 4" },
];

export function ProductGallery({ src, alt }: { src: string; alt: string }) {
  const [active, setActive] = useState(0);

  return (
    <Box sx={{ display: "flex", flexDirection: "column", gap: 1.5 }}>
      <Paper variant="outlined" sx={{ overflow: "hidden", borderRadius: 4 }} elevation={0}>
        <Box sx={{ position: "relative", width: "100%", aspectRatio: "1 / 1" }}>
          <Image
            src={src}
            alt={alt}
            fill
            sizes="(max-width: 900px) 100vw, 480px"
            style={{
              objectFit: "cover",
              display: "block",
              filter: `hue-rotate(${ANGLES[active].deg}deg)`,
              transition: "filter .3s",
            }}
          />
        </Box>
      </Paper>
      <Box sx={{ display: "flex", gap: 1 }}>
        {ANGLES.map((a, i) => (
          <Paper
            key={a.deg}
            variant={i === active ? "outlined" : "outlined"}
            elevation={0}
            onClick={() => setActive(i)}
            sx={{
              width: 72,
              borderRadius: 2,
              overflow: "hidden",
              cursor: "pointer",
              borderColor: i === active ? "primary.main" : "divider",
              borderWidth: i === active ? 2 : 1,
              flexShrink: 0,
            }}
          >
            <Box sx={{ position: "relative", width: "100%", aspectRatio: "1 / 1" }}>
              <Image
                src={src}
                alt={`${alt} — ${a.label}`}
                fill
                sizes="72px"
                style={{
                  objectFit: "cover",
                  display: "block",
                  filter: `hue-rotate(${a.deg}deg)`,
                }}
              />
            </Box>
          </Paper>
        ))}
      </Box>
    </Box>
  );
}
