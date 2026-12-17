"use client";

/** Header search box: submits GET /search — no JS state, the page is RSC. */

import TextField from "@mui/material/TextField";

export function SearchBox({ initialQuery = "" }: { initialQuery?: string }) {
  return (
    <form action="/search" method="GET" className="flex-1">
      <TextField
        type="text"
        name="q"
        defaultValue={initialQuery}
        fullWidth
        size="small"
        hiddenLabel
        placeholder="Найти на Hypermarket"
        sx={{
          bgcolor: "background.paper",
          borderRadius: 2,
          "& .MuiOutlinedInput-root": { borderRadius: 2 },
        }}
      />
    </form>
  );
}
