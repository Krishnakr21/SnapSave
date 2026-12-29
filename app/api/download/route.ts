import { NextRequest, NextResponse } from 'next/server';

const GO_DOWNLOAD_URL = process.env.GO_DOWNLOAD_URL || 'http://localhost:8085/api/v1/download';

export async function GET(req: NextRequest) {
  const { searchParams } = new URL(req.url);
  const targetUrl = searchParams.get('url');
  const filename = searchParams.get('filename') || 'SnapSave_Download.mp4';
  const audioUrl = searchParams.get('audio');
  const isPreview = searchParams.get('inline') === '1';

  if (!targetUrl) {
    return NextResponse.json(
      { success: false, message: 'Missing url parameter' },
      { status: 400 }
    );
  }

  // The Go backend decides which hosts may be fetched. Never fetch or redirect
  // to targetUrl from here: it comes straight from the visitor.
  try {
    const backendRes = await fetch(
      `${GO_DOWNLOAD_URL}?url=${encodeURIComponent(targetUrl)}&filename=${encodeURIComponent(filename)}` +
        (audioUrl ? `&audio=${encodeURIComponent(audioUrl)}` : '') +
        (isPreview ? '&inline=1' : ''),
      {
        cache: 'no-store',
        signal: req.signal,
        // Browsers ask for part of a video when someone seeks in it
        headers: isPreview && req.headers.has('range') ? { Range: req.headers.get('range')! } : undefined,
      }
    );

    if (!backendRes.ok || !backendRes.body) {
      return NextResponse.json(
        { success: false, message: 'This file could not be downloaded. Please look up the link again.' },
        { status: backendRes.status === 400 ? 400 : 502 }
      );
    }

    const headers = new Headers({
      'Content-Type': backendRes.headers.get('Content-Type') || 'application/octet-stream',
      'Content-Disposition':
        backendRes.headers.get('Content-Disposition') || 'attachment; filename="SnapSave_Download"',
      'Cache-Control': isPreview ? 'private, max-age=3600' : 'no-cache',
      'X-Content-Type-Options': 'nosniff',
    });
    for (const name of ['Content-Length', 'Content-Range', 'Accept-Ranges']) {
      const value = backendRes.headers.get(name);
      if (value) headers.set(name, value);
    }

    // Pass the file through as it arrives instead of holding it all in memory
    return new NextResponse(backendRes.body, { status: backendRes.status, headers });
  } catch (error) {
    console.error('Download failed:', error);
    return NextResponse.json(
      { success: false, message: 'Unable to reach the download server. Please try again later.' },
      { status: 502 }
    );
  }
}
