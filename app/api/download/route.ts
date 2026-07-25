import { NextRequest, NextResponse } from 'next/server';

const GO_DOWNLOAD_URL = process.env.GO_DOWNLOAD_URL || 'http://localhost:8085/api/v1/download';

export async function GET(req: NextRequest) {
  const { searchParams } = new URL(req.url);
  const targetUrl = searchParams.get('url');
  const filename = searchParams.get('filename') || 'SnapSave_Download.mp4';

  if (!targetUrl) {
    return NextResponse.json(
      { success: false, message: 'Missing url parameter' },
      { status: 400 }
    );
  }

  try {
    const backendDownloadUrl = `${GO_DOWNLOAD_URL}?url=${encodeURIComponent(targetUrl)}&filename=${encodeURIComponent(filename)}`;
    const backendRes = await fetch(backendDownloadUrl, {
      headers: {
        'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36',
        'Accept': '*/*',
      },
    });

    if (!backendRes.ok) {
      const cdnRes = await fetch(targetUrl);
      if (!cdnRes.ok) return NextResponse.redirect(targetUrl);
      const fileBuffer = await cdnRes.arrayBuffer();
      const contentType = cdnRes.headers.get('Content-Type') || 'application/octet-stream';
      return new NextResponse(fileBuffer, {
        status: 200,
        headers: {
          'Content-Type': contentType,
          'Content-Disposition': `attachment; filename="${filename}"`,
          'Cache-Control': 'no-cache',
        },
      });
    }

    const fileBuffer = await backendRes.arrayBuffer();
    const contentType = backendRes.headers.get('Content-Type') || 'application/octet-stream';

    return new NextResponse(fileBuffer, {
      status: 200,
      headers: {
        'Content-Type': contentType,
        'Content-Disposition': `attachment; filename="${filename}"`,
        'Cache-Control': 'no-cache',
      },
    });
  } catch (error) {
    return NextResponse.redirect(targetUrl);
  }
}
