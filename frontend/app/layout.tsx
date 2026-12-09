import type { Metadata } from "next";
import { AppShell } from "@/components/app-shell";
import { PracticeResultProvider } from "@/components/practice-result-provider";
import { AuthProvider } from "@/features/auth/auth-provider";
import "./globals.css";
export const metadata: Metadata = {
  title: {
    default: "LeadBass | はじめの一音から。",
    template: "%s | LeadBass",
  },
  description:
    "はじめの一音から、あなたのグルーヴへ。ベース初心者のための学習と演奏練習アプリ。",
};
export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="ja" data-scroll-behavior="smooth">
      <body>
        <AuthProvider>
          <PracticeResultProvider>
            <AppShell>{children}</AppShell>
          </PracticeResultProvider>
        </AuthProvider>
      </body>
    </html>
  );
}
