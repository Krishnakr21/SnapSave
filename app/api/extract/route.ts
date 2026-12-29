import { NextRequest, NextResponse } from 'next/server';

const GO_BACKEND_URL = process.env.GO_BACKEND_URL || 'http://localhost:8085/api/v1/extract';

export async function POST(req: NextRequest) {
  try {
    const body = await req.json();
    const { url, tool } = body;

    const targetInput = url ? url.trim() : '';

    if (!targetInput) {
      const isUsernameTool = tool === 'story' || tool === 'profile' || tool === 'highlights';
      return NextResponse.json(
        {
          success: false,
          errorCode: 'ERR_INVALID_INPUT',
          message: isUsernameTool ? 'Please enter an Instagram username' : 'Please enter an Instagram URL',
        },
        { status: 400 }
      );
    }

    // Forward request to Go Backend API Server
    const goRes = await fetch(GO_BACKEND_URL, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ url: targetInput, tool: tool || 'all' }),
      signal: AbortSignal.timeout(34000), // one page request (15s) plus the yt-dlp backup (16s)
    });

    const data = await goRes.json();
    return NextResponse.json(data, { status: goRes.status });
  } catch (err: any) {
    console.error('Error contacting Go Backend API Server:', err);
    return NextResponse.json(
      {
        success: false,
        errorCode: 'ERR_SERVER',
        message: 'Unable to connect to extraction backend server. Please try again later.',
      },
      { status: 500 }
    );
  }
}
