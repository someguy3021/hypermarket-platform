"use client";

// "Helpful" vote button on a review: one vote per browser (voter = session
// id or user id), count updates from the gateway response.
import ThumbUpIcon from "@mui/icons-material/ThumbUp";
import Box from "@mui/material/Box";
import IconButton from "@mui/material/IconButton";
import Typography from "@mui/material/Typography";
import { useState } from "react";

import { getSessionId } from "@/shared/lib/session";

const GATEWAY = process.env.NEXT_PUBLIC_GATEWAY_URL ?? "http://localhost:8090";

export function ReviewVoteButton({ reviewId, count }: { reviewId: string; count: number }) {
  const [votes, setVotes] = useState(count);
  const [voted, setVoted] = useState(false);

  return (
    <Box sx={{ display: "inline-flex", alignItems: "center", gap: 0.5 }}>
      <IconButton
        size="small"
        aria-label="Отзыв полезен"
        disabled={voted}
        onClick={async () => {
          try {
            const res = await fetch(`${GATEWAY}/api/v1/reviews/${reviewId}/vote`, {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({
                voter:
                  localStorage.getItem("hm_access")
                    ? localStorage.getItem("hm_access")
                    : getSessionId(),
              }),
            });
            const data = (await res.json()) as { helpful_count?: number };
            if (res.ok && typeof data.helpful_count === "number") {
              setVotes(data.helpful_count);
              setVoted(true);
            }
          } catch {
            // Vote failures are silent: the count stays as-is.
          }
        }}
      >
        <ThumbUpIcon fontSize="inherit" />
      </IconButton>
      <Typography variant="caption" color="text.secondary">
        Полезно ({votes})
      </Typography>
    </Box>
  );
}
