import type { Metadata } from "next";
import type { ReactNode } from "react";

// The Go server replaces __MOON_TOKEN__ in the served index.html with a per-process random token (FR-021).
export const metadata: Metadata = {
  title: "I Watch The Moon",
  other: { "moon-token": "__MOON_TOKEN__" },
};

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="th">
      <body>{children}</body>
    </html>
  );
}
