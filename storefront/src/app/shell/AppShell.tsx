import Box from "@mui/material/Box";
import Container from "@mui/material/Container";
import { ChatWidget } from "@/features/assistant-chat";
import { AppHeader } from "@/widgets/app-header/ui/AppHeader";
import { AppFooter } from "@/widgets/app-footer/ui/AppFooter";
import { MobileNav } from "@/widgets/mobile-nav/ui/MobileNav";

// Application shell: header on top, main filling at least the whole
// viewport (flexGrow), footer always pressed to the bottom — even on pages
// whose content is shorter than the screen. The mobile tab bar overlays the
// bottom edge, hence the extra padding on the footer for phones.
export function AppShell({ children }: { children: React.ReactNode }) {
  return (
    <Box sx={{ minHeight: "100dvh", display: "flex", flexDirection: "column" }}>
      <AppHeader />
      <Container
        component="main"
        maxWidth="lg"
        sx={{
          flexGrow: 1,
          py: { xs: 2, md: 3 },
          width: "100%",
          maxWidth: { lg: "lg" },
        }}
      >
        {children}
      </Container>
      <AppFooter />
      {/* AI-консультант (roadmap stage E4): плавающий чат на всех страницах. */}
      <ChatWidget />
      <MobileNav />
    </Box>
  );
}
