'use client';

import React, { useState, useEffect, useRef } from 'react';
import { Search, Clipboard, X, ArrowRight, Loader2, Sparkles, CheckCircle2 } from 'lucide-react';
import MediaResultCard, { MediaItem } from './MediaResultCard';
import ErrorStateCard from './ErrorStateCard';

interface DownloaderSectionProps {
  activeTab: string;
  setActiveTab: (tab: string) => void;
}

export default function DownloaderSection({ activeTab, setActiveTab }: DownloaderSectionProps) {
  const [urlInput, setUrlInput] = useState('');
  const [isParsing, setIsParsing] = useState(false);
  const [parseStep, setParseStep] = useState(0);
  const [parsedMedia, setParsedMedia] = useState<MediaItem | null>(null);
  // The list a highlight was opened from, so visitors can go back to it
  const [highlightList, setHighlightList] = useState<MediaItem | null>(null);
  const [errorState, setErrorState] = useState<{ code: string; message: string } | null>(null);

  // Set when a finished lookup switches the tab itself, so its result is kept
  const keepResultOnTabChange = useRef(false);

  // Automatically refresh and clear input state whenever tool tab changes
  useEffect(() => {
    if (keepResultOnTabChange.current) {
      keepResultOnTabChange.current = false;
      return;
    }
    setUrlInput('');
    setParsedMedia(null);
    setHighlightList(null);
    setErrorState(null);
    setIsParsing(false);
  }, [activeTab]);

  // Bring new results to the top of the screen. A highlight can be a hundred
  // items long, and the browser would otherwise stay part-way down the list.
  const resultsRef = useRef<HTMLDivElement>(null);
  const isOpeningHighlight = isParsing && highlightList !== null;
  useEffect(() => {
    if (parsedMedia || isOpeningHighlight) resultsRef.current?.scrollIntoView({ block: 'start' });
  }, [parsedMedia, isOpeningHighlight]);

  const isUsernameTool = activeTab === 'story' || activeTab === 'profile' || activeTab === 'highlights';

  const handlePaste = async () => {
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        setUrlInput(text);
        setErrorState(null);
      }
    } catch {
      setErrorState({
        code: 'ERR_INVALID_INPUT',
        message: 'Clipboard permission denied. Please paste manually.',
      });
    }
  };

  const validateInput = (input: string) => {
    const clean = input.trim();
    if (!clean) {
      return isUsernameTool
        ? 'Please enter an Instagram username or profile link (e.g. cristiano or @cristiano)'
        : 'Please enter a valid Instagram link';
    }

    if (activeTab === 'reels') {
      if (!clean.includes('/reel/') && !clean.includes('/reels/') && !clean.includes('instagram.com')) {
        return 'Please enter a valid Instagram Reel link (e.g. https://www.instagram.com/reel/...)';
      }
    }

    return null;
  };

  const handleStartParsing = async (customUrl?: string, fromHighlightList = false) => {
    const targetInput = (customUrl || urlInput).trim();
    const validationError = validateInput(targetInput);

    if (validationError) {
      setErrorState({
        code: 'ERR_INVALID_INPUT',
        message: validationError,
      });
      setParsedMedia(null);
      return;
    }

    setErrorState(null);
    setParsedMedia(null);
    setIsParsing(true);
    setParseStep(1);

    const step2Timer = setTimeout(() => setParseStep(2), 800);
    const step3Timer = setTimeout(() => setParseStep(3), 1800);

    try {
      const response = await fetch('/api/extract', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: targetInput, tool: activeTab }),
      });

      const data = await response.json();

      clearTimeout(step2Timer);
      clearTimeout(step3Timer);
      setIsParsing(false);

      if (data.success && data.media) {
        // Handle auto-redirection (e.g. Video URL points to Photo)
        if (data.media.redirectTo && data.media.redirectTo !== activeTab) {
          keepResultOnTabChange.current = true;
          setActiveTab(data.media.redirectTo);
        }
        setParsedMedia(data.media);
        if (!fromHighlightList) {
          setHighlightList(data.media.highlights?.length && !data.media.slides?.length ? data.media : null);
        }
      } else {
        setErrorState({
          code: data.errorCode || 'ERR_UNAVAILABLE',
          message: data.message || 'Could not extract media details. Please verify the URL or username.',
        });
      }
    } catch {
      clearTimeout(step2Timer);
      clearTimeout(step3Timer);
      setIsParsing(false);
      setErrorState({
        code: 'ERR_SERVER',
        message: 'Unable to connect to server. Please check your internet connection.',
      });
    }
  };

  const titlesMap: Record<string, { title: string; highlight: string; desc: string; placeholder: string }> = {
    all: {
      title: 'SnapSave - Instagram Downloader',
      highlight: 'Video, Cover, Profile & Audio',
      desc: 'Paste any Instagram link or profile URL to download HD Video, Cover Picture, Profile Picture, and Audio MP3 all together.',
      placeholder: 'Paste Instagram link here (e.g. https://www.instagram.com/reel/... or profile URL)',
    },
    reels: {
      title: 'Instagram Reels Downloader',
      highlight: 'Fast 4K Reels Saver',
      desc: 'Extract and download Instagram Reels with audio, high bitrate and crystal clear quality.',
      placeholder: 'Paste Instagram reel link here (e.g. https://www.instagram.com/reel/...)',
    },
    photo: {
      title: 'Instagram Post Downloader',
      highlight: 'Download Carousel Posts, Photos & Mixed Media',
      desc: 'Download high-resolution Carousel Posts, multi-item Photo & Video albums, and single posts.',
      placeholder: 'Paste Instagram post link (e.g. https://www.instagram.com/p/...)',
    },
    story: {
      title: 'Instagram Story Downloader',
      highlight: 'Anonymous Story Viewer & Saver',
      desc: 'View and save active public Instagram stories by username or story link.',
      placeholder: 'Enter Instagram username or profile link (e.g. cristiano or @cristiano)',
    },
    audio: {
      title: 'Instagram Audio Extractor',
      highlight: 'Convert Reels to MP3',
      desc: 'Extract high-bitrate MP3 audio sound directly from any Instagram Reel or video post.',
      placeholder: 'Paste Instagram reel link to extract MP3 (e.g. https://www.instagram.com/reel/...)',
    },
    profile: {
      title: 'Instagram Profile Pic Downloader',
      highlight: 'HD DP Viewer & Downloader',
      desc: 'Enter any Instagram username or profile link to view and download full resolution HD Profile Pictures.',
      placeholder: 'Enter Instagram username or profile link (e.g. cristiano or @cristiano)',
    },
    highlights: {
      title: 'Instagram Highlights Downloader',
      highlight: 'Save Highlights Albums',
      desc: 'Enter any Instagram username or profile link to browse and download story highlight albums.',
      placeholder: 'Enter Instagram username or profile link (e.g. cristiano or @cristiano)',
    },
  };

  const activeHeader = titlesMap[activeTab] || titlesMap.all;

  return (
    <section className="relative pt-12 pb-16 px-4 sm:px-6 lg:px-8 max-w-7xl mx-auto">
      {/* Background Glowing Ambient Orbs */}
      <div className="absolute top-1/4 left-1/2 -translate-x-1/2 -translate-y-1/2 w-96 h-96 bg-brand-500/20 rounded-full blur-[120px] pointer-events-none" />
      <div className="absolute top-1/3 right-10 w-80 h-80 bg-purple-600/15 rounded-full blur-[100px] pointer-events-none" />

      {/* Main Container */}
      <div className="relative z-10 max-w-4xl mx-auto text-center space-y-8">
        {/* Category Pills Header */}
        <div className="inline-flex items-center space-x-2 px-4 py-2 rounded-full bg-white/5 border border-white/10 text-xs font-semibold text-brand-400 backdrop-blur-md">
          <Sparkles className="w-4 h-4 text-amber-400" />
          <span>SnapSave Production Engine</span>
        </div>

        {/* Hero Title & Description */}
        <div className="space-y-4">
          <h1 className="text-4xl sm:text-5xl lg:text-6xl font-black text-white tracking-tight leading-tight">
            {activeHeader.title} <br className="hidden sm:inline" />
            <span className="gradient-text">{activeHeader.highlight}</span>
          </h1>
          <p className="text-base sm:text-lg text-gray-300 max-w-2xl mx-auto font-medium">
            {activeHeader.desc}
          </p>
        </div>

        {/* Input Bar & Downloader Box */}
        <div className="glass-panel p-3 sm:p-4 rounded-3xl border border-white/10 shadow-2xl space-y-4">
          <div className="flex flex-col sm:flex-row items-center gap-3">
            <div className="relative w-full flex items-center">
              <div className="absolute left-4 text-gray-400">
                <Search className="w-5 h-5" />
              </div>
              <input
                type="text"
                value={urlInput}
                onChange={(e) => {
                  setUrlInput(e.target.value);
                  if (errorState) setErrorState(null);
                }}
                onKeyDown={(e) => e.key === 'Enter' && handleStartParsing()}
                placeholder={activeHeader.placeholder}
                className="w-full bg-black/40 border border-white/10 rounded-2xl pl-12 pr-24 py-4 text-sm sm:text-base text-white placeholder-gray-500 focus:outline-none focus:border-brand-500 focus:ring-2 focus:ring-brand-500/20 transition-all"
              />

              {urlInput ? (
                <button
                  onClick={() => {
                    setUrlInput('');
                    setParsedMedia(null);
                    setErrorState(null);
                  }}
                  className="absolute right-4 text-gray-400 hover:text-white p-1 rounded-lg hover:bg-white/10 transition-colors"
                >
                  <X className="w-5 h-5" />
                </button>
              ) : (
                <button
                  onClick={handlePaste}
                  className="absolute right-3 flex items-center space-x-1.5 px-3 py-1.5 rounded-xl bg-white/10 hover:bg-white/20 text-gray-200 text-xs font-semibold border border-white/10 transition-all"
                >
                  <Clipboard className="w-3.5 h-3.5" />
                  <span className="hidden sm:inline">Paste</span>
                </button>
              )}
            </div>

            <button
              disabled={isParsing}
              onClick={() => handleStartParsing()}
              className="w-full sm:w-auto px-8 py-4 rounded-2xl bg-gradient-to-r from-brand-600 via-brand-500 to-pink-600 hover:from-brand-500 hover:to-pink-500 text-white font-black text-base transition-all duration-300 shadow-xl shadow-brand-500/30 flex items-center justify-center space-x-2 shrink-0 group transform hover:scale-[1.02] active:scale-[0.98] disabled:opacity-50"
            >
              {isParsing ? (
                <>
                  <Loader2 className="w-5 h-5 animate-spin" />
                  <span>Extracting...</span>
                </>
              ) : (
                <>
                  <span>Download</span>
                  <ArrowRight className="w-5 h-5 group-hover:translate-x-1 transition-transform" />
                </>
              )}
            </button>
          </div>
        </div>

        <div ref={resultsRef} className="space-y-8 scroll-mt-4 lg:scroll-mt-36 xl:scroll-mt-28">
        {/* Live Parsing Step Loader */}
        {isParsing && (
          <div className="glass-panel p-6 rounded-3xl border border-white/10 space-y-4 max-w-md mx-auto animate-in fade-in duration-300">
            <div className="flex items-center justify-center space-x-3 text-brand-400">
              <Loader2 className="w-6 h-6 animate-spin" />
              <span className="font-bold text-white text-sm">Fetching Real Instagram Data...</span>
            </div>
            <div className="space-y-2 text-xs text-left">
              <div className={`flex items-center space-x-2 ${parseStep >= 1 ? 'text-emerald-400 font-semibold' : 'text-gray-500'}`}>
                <CheckCircle2 className="w-4 h-4" />
                <span>1. Validating input & tool parameters</span>
              </div>
              <div className={`flex items-center space-x-2 ${parseStep >= 2 ? 'text-emerald-400 font-semibold' : 'text-gray-500'}`}>
                <CheckCircle2 className="w-4 h-4" />
                <span>2. Executing real Go engine scraper query</span>
              </div>
              <div className={`flex items-center space-x-2 ${parseStep >= 3 ? 'text-emerald-400 font-semibold' : 'text-gray-500'}`}>
                <CheckCircle2 className="w-4 h-4" />
                <span>3. Resolving direct media download streams</span>
              </div>
            </div>
          </div>
        )}

        {/* Error State Card (when extraction fails or invalid input) */}
        {errorState && !isParsing && (
          <ErrorStateCard
            errorCode={errorState.code}
            message={errorState.message}
            onRetry={() => {
              setErrorState(null);
              handleStartParsing();
            }}
          />
        )}

        {highlightList && highlightList !== parsedMedia && !isParsing && (
          <button
            onClick={() => {
              setErrorState(null);
              setParsedMedia(highlightList);
            }}
            className="px-4 py-2 rounded-xl text-xs font-semibold text-gray-200 hover:text-white bg-white/5 hover:bg-white/10 border border-white/10 transition-all"
          >
            ← All highlights by @{highlightList.authorHandle}
          </button>
        )}

        {/* Display Parsed Media Result Card */}
        {parsedMedia && !isParsing && (
          <MediaResultCard
            key={parsedMedia.id}
            media={parsedMedia}
            onOpenHighlight={(id) => handleStartParsing(`https://www.instagram.com/stories/highlights/${id}/`, true)}
            activeTab={activeTab}
            onReset={() => {
              setParsedMedia(null);
              setHighlightList(null);
              setUrlInput('');
              setErrorState(null);
            }}
          />
        )}
        </div>
      </div>
    </section>
  );
}
