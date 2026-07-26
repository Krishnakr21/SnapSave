# 🚀 SnapSave — Instagram Media Downloader Suite

A modern, full-stack Instagram media downloader built with **Next.js 14** and a **Go** backend engine. Download Instagram Reels, Posts, IGTV Videos, Profile Pictures, and Audio/MP3 in original quality.

## Features

- **Reels Downloader** — Download Instagram Reels in original HD/4K quality with real playable video preview
- **Post Downloader** — Download single photos or full carousel albums (mixed photos + videos) at original resolution
- **IGTV Video Downloader** — Download IGTV and regular video posts in highest available quality
- **Profile Picture Downloader** — Download HD profile pictures (320×320+) from any public account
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
- **yt-dlp** for video extraction
- **FFmpeg** for audio transcoding
- Instagram API integration with session-based auth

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

# Set up backend environment
cp backend/.env.example backend/.env
# Edit backend/.env with your Instagram session credentials

# Start the backend
cd backend && go run .

# Start the frontend (new terminal)
npm run dev
```

### Environment Variables

Create `backend/.env`:
```
INSTAGRAM_SESSION_ID=your_session_id
INSTAGRAM_CSRF_TOKEN=your_csrf_token
INSTAGRAM_DS_USER_ID=your_user_id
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

