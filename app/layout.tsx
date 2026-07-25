import type { Metadata } from 'next';
import { Inter } from 'next/font/google';
import './globals.css';
import SeoStructuredData from '@/components/SeoStructuredData';

const inter = Inter({
  subsets: ['latin'],
  display: 'swap',
  variable: '--font-inter',
});

export const metadata: Metadata = {
  title: 'SnapSave - Best Instagram Downloader | Download Reels, Videos, Photos & Stories 4K/HD',
  description:
    'Free online Instagram Downloader tool by SnapSave. Download Instagram Videos, Reels, Photos, Stories, IGTV & MP3 Audio in original high definition 1080p and 4K without watermark or login.',
  keywords: [
    'SnapSave',
    'Instagram Downloader',
    'Download Instagram Reels',
    'Instagram Video Downloader 4K',
    'Save Instagram Story',
    'Instagram Photo Downloader',
    'Convert Reel to MP3',
    'SnapInsta',
    'IG Downloader online',
  ],
  authors: [{ name: 'SnapSave Team' }],
  creator: 'SnapSave',
  publisher: 'SnapSave',
  metadataBase: new URL('https://snapsave.app'),
  alternates: {
    canonical: '/',
  },
  openGraph: {
    title: 'SnapSave - Ultimate Instagram Downloader in 4K & Full HD',
    description:
      'Download Instagram Videos, Reels, Stories, Photos & Audio effortlessly with SnapSave. 100% free, fast CDN, no account required.',
    url: 'https://snapsave.app',
    siteName: 'SnapSave',
    images: [
      {
        url: 'https://images.unsplash.com/photo-1611162617474-5b21e879e113?w=1200&auto=format&fit=crop&q=80',
        width: 1200,
        height: 630,
        alt: 'SnapSave Instagram Downloader Preview',
      },
    ],
    locale: 'en_US',
    type: 'website',
  },
  twitter: {
    card: 'summary_large_image',
    title: 'SnapSave - Best Instagram Downloader 4K/HD',
    description:
      'Download Instagram Videos, Reels, Photos & Stories in 4K/1080p HD. Fast, free, and private.',
    images: ['https://images.unsplash.com/photo-1611162617474-5b21e879e113?w=1200&auto=format&fit=crop&q=80'],
  },
  robots: {
    index: true,
    follow: true,
    googleBot: {
      index: true,
      follow: true,
      'max-video-preview': -1,
      'max-image-preview': 'large',
      'max-snippet': -1,
    },
  },
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className={`${inter.variable} dark`}>
      <head>
        <SeoStructuredData />
        <link rel="icon" href="/favicon.ico" sizes="any" />
      </head>
      <body className="bg-slate-950 text-gray-100 antialiased selection:bg-brand-500 selection:text-white min-h-screen flex flex-col justify-between">
        {children}
      </body>
    </html>
  );
}
