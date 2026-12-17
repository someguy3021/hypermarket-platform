import Box from "@mui/material/Box";
import Skeleton from "@mui/material/Skeleton";
import Stack from "@mui/material/Stack";

// Loading skeletons mirroring each page layout, used by the route-level
// loading.tsx files (App Router streams them while RSC data is in flight).

export function ProductCardSkeleton() {
  return (
    <Box sx={{ border: 1, borderColor: "divider", borderRadius: 3, overflow: "hidden" }}>
      <Skeleton variant="rectangular" sx={{ aspectRatio: "1 / 1" }} />
      <Box sx={{ p: 1.5 }}>
        <Skeleton width="40%" height={16} />
        <Skeleton width="90%" height={22} sx={{ mt: 0.5 }} />
        <Skeleton width="55%" height={28} sx={{ mt: 1 }} />
        <Stack direction="row" spacing={1} sx={{ mt: 1.5 }}>
          <Skeleton width="55%" height={36} />
          <Skeleton width="35%" height={36} />
        </Stack>
      </Box>
    </Box>
  );
}

export function CatalogGridSkeleton({ count = 8 }: { count?: number }) {
  return (
    <Box>
      <Skeleton width={160} height={32} sx={{ mb: 2 }} />
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr 1fr", sm: "repeat(3, 1fr)", lg: "repeat(4, 1fr)" }, gap: 2 }}>
        {Array.from({ length: count }, (_, i) => (
          <ProductCardSkeleton key={i} />
        ))}
      </Box>
    </Box>
  );
}

export function ProductPageSkeleton() {
  return (
    <Box>
      <Skeleton width={220} height={20} sx={{ mb: 2 }} />
      <Box sx={{ display: "grid", gridTemplateColumns: { xs: "1fr", md: "1fr 1fr" }, gap: 3 }}>
        <Skeleton variant="rectangular" sx={{ aspectRatio: "1 / 1", borderRadius: 3 }} />
        <Box>
          <Skeleton width="35%" height={18} />
          <Skeleton width="80%" height={38} sx={{ mt: 1 }} />
          <Skeleton width="30%" height={40} sx={{ mt: 1.5 }} />
          <Skeleton width="100%" height={44} sx={{ mt: 2 }} />
          <Skeleton width="70%" height={16} sx={{ mt: 1 }} />
        </Box>
      </Box>
    </Box>
  );
}

export function ListSkeleton({ rows = 4 }: { rows?: number }) {
  return (
    <Box>
      <Skeleton width={140} height={32} sx={{ mb: 2 }} />
      <Stack spacing={1.5}>
        {Array.from({ length: rows }, (_, i) => (
          <Stack key={i} direction="row" spacing={2} sx={{ alignItems: "center", bgcolor: "background.paper", border: 1, borderColor: "divider", borderRadius: 3, p: 2 }}>
            <Skeleton variant="rectangular" width={44} height={44} sx={{ borderRadius: 2 }} />
            <Box sx={{ flexGrow: 1 }}>
              <Skeleton width="45%" height={20} />
            </Box>
            <Skeleton width="15%" height={20} />
          </Stack>
        ))}
      </Stack>
    </Box>
  );
}

export function FormCardSkeleton() {
  return (
    <Stack spacing={2} sx={{ maxWidth: 400, mx: "auto", mt: 6 }}>
      <Skeleton width="45%" height={34} sx={{ mx: "auto" }} />
      <Skeleton variant="rectangular" height={56} sx={{ borderRadius: 2 }} />
      <Skeleton variant="rectangular" height={56} sx={{ borderRadius: 2 }} />
      <Skeleton variant="rectangular" height={42} sx={{ borderRadius: 2 }} />
    </Stack>
  );
}
