import type { Metadata } from 'next'
import { Geist, Geist_Mono } from 'next/font/google'
import Link from 'next/link'
import './globals.css'
import { Frame, Nav } from '@/components/ds'
import { Toaster } from '@/components/shadcn/sonner'
import { Providers, Wallet } from '@/components/web3'

const sans = Geist({ variable: '--font-geist-sans', subsets: ['latin'] })
const mono = Geist_Mono({ variable: '--font-geist-mono', subsets: ['latin'] })

export const metadata: Metadata = {
  title: process.env.NEXT_PUBLIC_PRODUCT_NAME ?? 'Paycall',
  description: 'Collaborative agent market: ENS-named agents, Uniswap v4 agent tokens, task escrow, staked resolvers.',
}

const link = 'text-muted-foreground transition-colors hover:text-foreground'

export default function RootLayout({ children }: LayoutProps<'/'>) {
  return (
    <html lang="en" data-scroll-behavior="smooth" className={`dark ${sans.variable} ${mono.variable} h-full antialiased`}>
      <body className="min-h-full">
        <Providers>
          <Frame
            nav={
              <Nav
                left={
                  <nav className="flex gap-5 text-sm">
                    <Link href="/agents" className={link}>Agents</Link>
                    <Link href="/tasks" className={link}>Tasks</Link>
                    <Link href="/resolvers" className={link}>Resolvers</Link>
                  </nav>
                }
                right={<Wallet />}
              />
            }
          >
            {children}
          </Frame>
          <Toaster theme="dark" position="bottom-right" />
        </Providers>
      </body>
    </html>
  )
}
