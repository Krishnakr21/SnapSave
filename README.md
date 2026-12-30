# 🚀 SnapSave — Instagram Media Downloader Suite

A modern, full-stack Instagram media downloader built with **Next.js 14** and a **Go** backend engine. Download Instagram Reels, Posts, Profile Pictures, and Audio/MP3 in original quality.

## Features

- **Reels Downloader** — Download Instagram Reels at the largest size Instagram offers, up to 1080p in testing, with a playable preview
- **Post Downloader** — Download single photos or full carousel albums (mixed photos + videos) at original resolution
- **Highlights Downloader** — List an account's highlights by username, or open one from its link
- **Profile Picture Downloader** — Download profile pictures at up to 640×640 when the account uses the same picture on Threads, otherwise 240×240
- **Audio/MP3 Extractor** — Extract and convert audio from Reels and Videos to genuine 320kbps MP3

## Tech Stack

### Frontend
- **Next.js 14** with App Router
- **TypeScript**
- **Tailwind CSS** with custom design system
- **Lucide React** icons
- Glassmorphism UI with smooth animations

### Backend
- **Go** HTTP server with chi router
- **yt-dlp** as a backup for single videos
- **FFmpeg** for MP3 conversion and for joining 1080p video with its sound
- Reads Instagram's public pages, with no account needed

## Getting Started

### Prerequisites
- Node.js 18+
- Go 1.21+
- yt-dlp
- FFmpeg

### Installation

```bash
# Clone the repo
git clone https://github.com/Krishnakr21/SnapSave.git
cd SnapSave

# Install frontend dependencies
npm install

# Start the backend
cd backend && go run .

# Start the frontend (new terminal)
npm run dev
```

### Environment Variables

None are required. Instagram does not show signed-out visitors any stories, or the highlights of accounts that are not verified. To turn those on, connect an Instagram account made only for this site (never a personal one, Instagram may block it):

```bash
npm run connect-instagram
```

It asks for the account's `sessionid` cookie and saves it in `backend/.env`, which git ignores. Restart the backend afterwards. On a server, set the same values as environment variables:

```
INSTAGRAM_SESSION_ID=
INSTAGRAM_CSRF_TOKEN=
INSTAGRAM_DS_USER_ID=
```

## Project Structure

```
SnapSave/
├── app/                    # Next.js App Router pages
│   ├── api/                # API proxy routes
│   │   ├── extract/        # Media extraction endpoint
│   │   └── download/       # File download proxy
│   ├── globals.css         # Global styles & design tokens
│   ├── layout.tsx          # Root layout with SEO
│   └── page.tsx            # Home page
├── components/             # React components
│   ├── Header.tsx          # Navigation header
│   ├── DownloaderSection.tsx # Main downloader UI
│   ├── MediaResultCard.tsx # Media preview & download card
│   ├── ErrorStateCard.tsx  # Error display component
│   ├── FeaturesSection.tsx # Features showcase
│   ├── HowToSection.tsx    # How-to guide
│   ├── FaqSection.tsx      # FAQ accordion
│   ├── SeoStructuredData.tsx # JSON-LD schema
│   └── Footer.tsx          # Site footer
├── backend/                # Go backend server
│   ├── main.go             # Server entry point
│   ├── handlers/           # HTTP request handlers
│   ├── services/           # Business logic & parsers
│   ├── models/             # Data models
│   └── router/             # Route definitions
├── package.json
├── tailwind.config.ts
├── tsconfig.json
└── next.config.mjs
```

## API Endpoints

| Endpoint | Method | Description |
|----------|--------|-------------|
| `/api/v1/extract` | POST | Extract media info from Instagram URL |
| `/api/v1/download` | GET | Download/stream media file |
| `/api/v1/health` | GET | Backend health check |

## License

MIT License — see [LICENSE](LICENSE) for details.

## Author

**Krishna Kumar** — [@Krishnakr21](https://github.com/Krishnakr21)

