"use client";

// Records the product in the client viewing history once the card renders.
import { useEffect } from "react";

import type { Product } from "@/entities/product";
import { trackRecent } from "@/shared/lib/collections";

export function TrackRecent({ product }: { product: Product }) {
  useEffect(() => {
    trackRecent(product);
  }, [product]);
  return null;
}
