'use client';

import React, { useState } from 'react';
import { Download, Film, Image as ImageIcon, Music, CheckCircle2, Share2, Sparkles, Play, ChevronLeft, ChevronRight, Volume2, User, Layers, Video as VideoIcon } from 'lucide-react';

export interface MediaItem {
  id: string;
  type: 'video' | 'reel' | 'photo' | 'story' | 'carousel' | 'audio' | 'profile' | 'highlight';
  author: string;
  authorAvatar: string;
  authorHandle: string;
  title: string;
  likes: string;
  comments: string;
  slides?: Array<{
    type: 'image' | 'video';
    url: string;
    thumb: string;
    resolution?: string;
    filename?: string;
    hasAudio?: boolean;
    bestVideo?: string;
    bestAudio?: string;
  }>;
  highlights?: Array<{
    id: string;
    title: string;
    coverPic: string;
  }>;
  qualityOptions: Array<{
    label: string;
    resolution: string;
    size: string;
    format: string;
    url: string;
    badge?: string;
    audioUrl?: string;
    filename?: string;
  }>;
}

const FALLBACK_IMAGE = 'https://images.unsplash.com/photo-1611162617474-5b21e879e113?w=800&auto=format&fit=crop&q=80';

// Previews that Instagram blocks on other websites go through our own server
const previewUrl = (url?: string) =>
  url ? `/api/download?inline=1&url=${encodeURIComponent(url.replace(/&amp;/g, '&'))}` : undefined;

// Loads straight from Instagram, and through our server only if that is blocked
function PreviewImage({ url, ...props }: { url?: string } & React.ImgHTMLAttributes<HTMLImageElement>) {
  const [useServer, setUseServer] = useState(false);
  const direct = url ? url.replace(/&amp;/g, '&') : FALLBACK_IMAGE;
  return (
    <img
      {...props}
      src={useServer ? previewUrl(url) : direct}
      referrerPolicy="no-referrer"
      onError={() => url && setUseServer(true)}
    />
  );
}

// Shows the cover, and loads the video only when someone presses play
function PreviewVideo({ url, cover, label }: { url: string; cover?: string; label: string }) {
  const [isPlaying, setIsPlaying] = useState(false);
  if (isPlaying) {
    return <video src={previewUrl(url)} poster={previewUrl(cover)} controls autoPlay playsInline className="w-full h-full object-contain" />;
  }
  return (
    <button type="button" onClick={() => setIsPlaying(true)} aria-label={`Play ${label}`} className="group/play relative block w-full h-full">
      {cover && <PreviewImage url={cover} alt="" loading="lazy" className="w-full h-full object-contain" />}
      <span className="absolute inset-0 flex items-center justify-center">
        <span className="w-14 h-14 rounded-full bg-black/60 backdrop-blur-md border border-white/30 flex items-center justify-center transition-transform group-hover/play:scale-110">
          <Play className="w-6 h-6 text-white fill-white ml-0.5" />
        </span>
      </span>
    </button>
  );
}

interface MediaResultCardProps {
  media: MediaItem;
  activeTab?: string;
  onReset: () => void;
  onOpenHighlight?: (id: string) => void;
}

export default function MediaResultCard({ media, activeTab = 'all', onReset, onOpenHighlight }: MediaResultCardProps) {
  const [activeSlideIndex, setActiveSlideIndex] = useState(0);
  const [downloadingFormat, setDownloadingFormat] = useState<string | null>(null);
  const [downloadProgress, setDownloadProgress] = useState(0);
  const [downloadCompleted, setDownloadCompleted] = useState<string | null>(null);

  const handleDownload = async (formatLabel: string, rawUrl: string, formatExt: string, customIndex?: number, customFilename?: string, audioUrl?: string) => {
    const downloadKey = customIndex !== undefined ? `${formatLabel}-${customIndex}` : formatLabel;
    setDownloadingFormat(downloadKey);
    setDownloadProgress(35);

    let safeFilename = customFilename;
    if (!safeFilename) {
      safeFilename = `SnapSave_${media.authorHandle}_${formatLabel.replace(/[^a-zA-Z0-9]/g, '_')}.${formatExt.toLowerCase()}`;
    }
    const downloadApiUrl = `/api/download?url=${encodeURIComponent(rawUrl)}&filename=${encodeURIComponent(safeFilename)}${audioUrl ? `&audio=${encodeURIComponent(audioUrl)}` : ''}`;

    try {
      setDownloadProgress(75);

      const hiddenLink = document.createElement('a');
      hiddenLink.href = downloadApiUrl;
      hiddenLink.download = safeFilename;
      document.body.appendChild(hiddenLink);
      hiddenLink.click();
      document.body.removeChild(hiddenLink);

      setDownloadProgress(100);
      setDownloadingFormat(null);
      setDownloadCompleted(downloadKey);

      setTimeout(() => setDownloadCompleted(null), 4000);
    } catch {
      setDownloadingFormat(null);
      window.location.href = downloadApiUrl;
    }
  };

  const isMultiItemView = media.slides && (media.slides.length > 1 || media.type === 'highlight' || media.type === 'story' || media.type === 'carousel');

  return (
    <div className="w-full space-y-8 animate-in fade-in duration-500">
      {/* Author Bar */}
      <div className="glass-panel rounded-3xl p-6 border border-white/10 shadow-2xl flex flex-col sm:flex-row items-start sm:items-center justify-between gap-4">
        <div className="flex items-center space-x-4">
          <PreviewImage
            url={media.authorAvatar}
            alt={media.author}
            className="w-14 h-14 rounded-full ring-2 ring-brand-500/50 object-cover shadow-lg"
          />
          <div>
            <div className="flex items-center space-x-2">
              <h3 className="text-lg font-bold text-white">{media.author}</h3>
              <CheckCircle2 className="w-4 h-4 text-blue-400 fill-blue-400/20" />
              {media.authorHandle && (
                <span className="px-2 py-0.5 rounded-md bg-white/10 text-gray-300 text-xs font-mono">
                  @{media.authorHandle}
                </span>
              )}
            </div>
            <p className="text-xs text-gray-400 line-clamp-1 mt-0.5">{media.title}</p>
          </div>
        </div>

        <div className="flex items-center space-x-3 text-xs text-gray-400">
          <span className="flex items-center space-x-1 px-3 py-1.5 rounded-xl bg-white/5 border border-white/10">
            <Sparkles className="w-3.5 h-3.5 text-amber-400" />
            <span>{media.likes || 'Highlight Media'}</span>
          </span>

          {!media.slides?.length && media.highlights && (
            <span className="flex items-center space-x-1 px-3 py-1.5 rounded-xl bg-brand-500/20 border border-brand-500/30 text-brand-300 font-bold">
              <Layers className="w-3.5 h-3.5" />
              <span>{media.comments}</span>
            </span>
          )}

          {media.slides && media.slides.length > 0 && (
            <span className="flex items-center space-x-1 px-3 py-1.5 rounded-xl bg-brand-500/20 border border-brand-500/30 text-brand-300 font-bold">
              <Layers className="w-3.5 h-3.5" />
              <span>{media.slides.length} {media.slides.length === 1 ? 'Item' : 'Items'} Found</span>
            </span>
          )}

          <button
            onClick={onReset}
            className="px-4 py-2 rounded-xl text-xs font-semibold text-brand-400 hover:text-white bg-brand-500/10 hover:bg-brand-500/20 border border-brand-500/30 transition-all"
          >
            Download Another
          </button>
        </div>
      </div>

      {!media.slides?.length && media.highlights ? (
        /* HIGHLIGHT PICKER: choose which album to open */
        <div className="space-y-6">
          <h4 className="text-lg font-bold text-white flex items-center space-x-2">
            <Layers className="w-5 h-5 text-brand-400" />
            <span>Choose a highlight to open</span>
          </h4>
          <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-4">
            {media.highlights.map((highlight) => (
              <button
                key={highlight.id}
                onClick={() => onOpenHighlight?.(highlight.id)}
                className="glass-panel rounded-3xl p-4 border border-white/10 hover:border-brand-500/40 transition-all flex flex-col items-center space-y-3"
              >
                <PreviewImage
                  url={highlight.coverPic}
                  alt=""
                  className="w-24 h-24 rounded-full object-cover ring-2 ring-brand-500/50"
                />
                <span className="text-sm font-bold text-white line-clamp-1">{highlight.title || 'Highlight'}</span>
              </button>
            ))}
          </div>
        </div>
      ) : /* MULTI-ITEM GRID LAYOUT (albums, highlights and stories) */
      isMultiItemView ? (
        <div className="space-y-6">
          <div className="flex items-center justify-between">
            <h4 className="text-lg font-bold text-white flex items-center space-x-2">
              <Layers className="w-5 h-5 text-brand-400" />
              <span>All items ({media.comments})</span>
            </h4>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6 items-start">
            {media.slides!.map((slide, idx) => {
              const isVideo = slide.type === 'video';
              const name = slide.filename || `SnapSave_${media.authorHandle}_${idx + 1}`;
              const mainLabel = isVideo ? 'video' : 'photo';
              const isDownloadingMain = downloadingFormat === `${mainLabel}-${idx}`;
              const isCompletedMain = downloadCompleted === `${mainLabel}-${idx}`;
              const extras: Array<{ label: string; text: string; url: string; ext: string; file: string }> = [];
              if (isVideo && slide.bestVideo) {
                extras.push({ label: 'standard', text: 'Standard MP4 (plays on every device)', url: slide.url, ext: 'MP4', file: `${name}.mp4` });
              }
              if (isVideo && slide.hasAudio) {
                extras.push({ label: 'mp3', text: 'Download MP3', url: slide.url, ext: 'MP3', file: `${name}.mp3` });
              }
              if (isVideo && slide.thumb) {
                extras.push({ label: 'cover', text: 'Download cover (JPG)', url: slide.thumb, ext: 'JPG', file: `${name}_cover.jpg` });
              }

              return (
                <div
                  key={idx}
                  className="glass-panel rounded-3xl p-4 border border-white/10 shadow-xl flex flex-col justify-between space-y-4 hover:border-brand-500/40 transition-all duration-300 group"
                >
                  {/* Media Preview Box */}
                  <div className="relative w-full aspect-[4/5] rounded-2xl overflow-hidden bg-slate-900 border border-white/10 shadow-inner flex items-center justify-center">
                    {isVideo ? (
                      <PreviewVideo url={slide.url} cover={slide.thumb} label={`item ${idx + 1}`} />
                    ) : (
                      <PreviewImage
                        url={slide.thumb || slide.url}
                        alt={`Item ${idx + 1}`}
                        loading="lazy"
                        className="w-full h-full object-contain"
                      />
                    )}

                    {/* Top Right Format Badge (MP4 vs JPG) */}
                    <div className="absolute top-3 right-3 px-2.5 py-1 rounded-xl bg-black/80 backdrop-blur-md border border-white/20 text-white text-xs font-mono font-bold flex items-center space-x-1.5 shadow-lg pointer-events-none">
                      {isVideo ? (
                        <>
                          <VideoIcon className="w-3.5 h-3.5 text-brand-400" />
                          <span className="text-brand-300">MP4</span>
                        </>
                      ) : (
                        <>
                          <ImageIcon className="w-3.5 h-3.5 text-pink-400" />
                          <span className="text-pink-300">JPG</span>
                        </>
                      )}
                    </div>

                    {/* Item Number Badge */}
                    <div className="absolute top-3 left-3 px-2.5 py-1 rounded-lg bg-black/80 backdrop-blur-md border border-white/20 text-white text-[11px] font-mono font-bold pointer-events-none">
                      #{idx + 1}
                    </div>
                  </div>

                  {/* Resolution Bar & Download Buttons */}
                  <div className="space-y-2">
                    {/* Resolution Selector Pill */}
                    <div className="w-full bg-white/5 border border-white/10 rounded-xl px-3 py-1.5 text-center text-xs font-mono text-gray-300 font-semibold flex items-center justify-between">
                      <span className="text-gray-400">Resolution</span>
                      <span className="text-brand-300 font-bold">{slide.resolution || 'Original'}</span>
                    </div>

                    {/* Primary Download Button */}
                    <button
                      disabled={isDownloadingMain}
                      onClick={() =>
                        handleDownload(
                          mainLabel,
                          isVideo && slide.bestVideo ? slide.bestVideo : slide.url,
                          isVideo ? 'MP4' : 'JPG',
                          idx,
                          isVideo ? `${name}${slide.bestVideo ? '_best' : ''}.mp4` : `${name}.jpg`,
                          isVideo && slide.bestVideo ? slide.bestAudio : undefined
                        )
                      }
                      className={`w-full py-3 rounded-xl font-bold text-xs transition-all flex items-center justify-center space-x-2 shadow-lg ${
                        isCompletedMain
                          ? 'bg-emerald-500 text-white shadow-emerald-500/20'
                          : isDownloadingMain
                          ? 'bg-gray-800 text-brand-400 cursor-wait'
                          : 'bg-gradient-to-r from-brand-600 via-brand-500 to-pink-600 hover:from-brand-500 hover:to-pink-500 text-white shadow-brand-500/30 hover:scale-[1.01]'
                      }`}
                    >
                      {isDownloadingMain ? (
                        <div className="flex items-center space-x-2">
                          <div className="w-4 h-4 border-2 border-brand-400 border-t-transparent rounded-full animate-spin"></div>
                          <span>{downloadProgress}%</span>
                        </div>
                      ) : isCompletedMain ? (
                        <div className="flex items-center space-x-2">
                          <CheckCircle2 className="w-4 h-4" />
                          <span>Downloaded!</span>
                        </div>
                      ) : (
                        <div className="flex items-center space-x-2">
                          <Download className="w-4 h-4" />
                          <span>{isVideo ? 'Download Video (MP4)' : 'Download Photo (JPG)'}</span>
                        </div>
                      )}
                    </button>

                    {/* Other formats of the same item */}
                    {extras.map((extra) => (
                      <button
                        key={extra.label}
                        disabled={downloadingFormat === `${extra.label}-${idx}`}
                        onClick={() => handleDownload(extra.label, extra.url, extra.ext, idx, extra.file)}
                        className="w-full py-2 rounded-xl bg-white/5 hover:bg-white/10 text-gray-300 font-semibold text-[11px] border border-white/10 transition-colors flex items-center justify-center space-x-1.5"
                      >
                        {extra.ext === 'MP3' ? <Music className="w-3 h-3 text-gray-400" /> : <Download className="w-3 h-3 text-gray-400" />}
                        <span>{extra.text}</span>
                      </button>
                    ))}
                  </div>
                </div>
              );
            })}
          </div>
        </div>
      ) : (
        /* SINGLE-ITEM VIEW (For Single Reel or Profile Pic) */
        <div className="glass-panel rounded-3xl p-6 sm:p-8 border border-white/10 shadow-2xl space-y-6">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-8 items-center">
            {/* Preview Box */}
            <div className="lg:col-span-5 relative group flex flex-col items-center">
              {media.type === 'audio' ? (
                <div className="relative w-full max-w-sm aspect-square rounded-2xl overflow-hidden bg-slate-900 border border-white/10 shadow-2xl p-6 flex flex-col items-center justify-between">
                  <div className="relative w-28 h-28 rounded-2xl overflow-hidden ring-4 ring-brand-500/40 shadow-2xl mt-2">
                    <PreviewImage
                      url={media.authorAvatar}
                      alt={media.author}
                      className="w-full h-full object-cover"
                    />
                    <div className="absolute inset-0 bg-black/20 flex items-center justify-center">
                      <Music className="w-8 h-8 text-white animate-pulse" />
                    </div>
                  </div>

                  <div className="w-full text-center space-y-1 my-2">
                    <p className="font-bold text-white text-sm line-clamp-1">{media.title}</p>
                    <p className="text-xs text-brand-400 font-semibold">@{media.authorHandle || media.author}</p>
                  </div>

                  <audio
                    controls
                    preload="metadata"
                    src={previewUrl(media.qualityOptions[0]?.url || media.slides?.[0]?.url)}
                    className="w-full rounded-xl accent-brand-500"
                  />

                  <div className="absolute top-4 left-4 px-3 py-1 rounded-full bg-black/60 backdrop-blur-md border border-white/20 text-white text-xs font-semibold flex items-center space-x-1.5">
                    <Music className="w-3.5 h-3.5 text-brand-400" />
                    <span>MP3</span>
                  </div>
                </div>
              ) : media.type === 'reel' || media.type === 'video' || (media.slides && media.slides[activeSlideIndex]?.type === 'video') ? (
                <div className="relative w-full max-w-sm aspect-[9/16] rounded-2xl overflow-hidden bg-slate-900 border border-white/10 shadow-2xl">
                  <PreviewVideo
                    url={media.slides?.[activeSlideIndex]?.url || media.qualityOptions[0]?.url}
                    cover={media.slides?.[activeSlideIndex]?.thumb || media.authorAvatar}
                    label="video"
                  />
                  <div className="absolute top-4 left-4 px-3 py-1 rounded-full bg-black/60 backdrop-blur-md border border-white/20 text-white text-xs font-semibold flex items-center space-x-1.5 pointer-events-none">
                    <Film className="w-3.5 h-3.5 text-brand-400" />
                    <span>Video preview</span>
                  </div>
                </div>
              ) : (
                <div className={`relative w-full max-w-sm ${media.type === 'profile' ? 'aspect-square' : 'aspect-[4/5]'} rounded-2xl overflow-hidden bg-slate-900 border border-white/10 shadow-2xl`}>
                  <PreviewImage
                    url={media.slides ? (media.slides[activeSlideIndex]?.url || media.slides[activeSlideIndex]?.thumb) : media.authorAvatar}
                    alt={media.author}
                    className="w-full h-full object-contain"
                  />
                  <div className="absolute inset-0 bg-gradient-to-t from-black/80 via-transparent to-black/20" />

                  <div className="absolute top-4 left-4 px-3 py-1 rounded-full bg-black/60 backdrop-blur-md border border-white/20 text-white text-xs font-semibold flex items-center space-x-1.5">
                    {media.type === 'profile' ? (
                      <>
                        <ImageIcon className="w-3.5 h-3.5 text-pink-400" />
                        <span>Profile picture</span>
                      </>
                    ) : (
                      <>
                        <Film className="w-3.5 h-3.5 text-brand-400" />
                        <span>Photo preview</span>
                      </>
                    )}
                  </div>
                </div>
              )}
            </div>

            {/* Quality Options Column */}
            <div className="lg:col-span-7 space-y-4">
              <h4 className="text-base font-bold text-white flex items-center space-x-2">
                <Download className="w-5 h-5 text-brand-400" />
                <span>Available Quality Formats</span>
              </h4>

              <div className="space-y-3">
                {media.qualityOptions.map((option, idx) => {
                  const isDownloading = downloadingFormat === option.label;
                  const isCompleted = downloadCompleted === option.label;

                  return (
                    <div
                      key={idx}
                      className="glass-card rounded-2xl p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-4 border-white/5 hover:border-brand-500/40 transition-all group"
                    >
                      <div className="space-y-1">
                        <div className="flex items-center space-x-2">
                          <span className="font-bold text-white text-sm">{option.label}</span>
                          {option.badge && (
                            <span className="px-2 py-0.5 rounded-md text-[10px] font-bold uppercase bg-gradient-to-r from-amber-500 to-brand-500 text-black">
                              {option.badge}
                            </span>
                          )}
                        </div>
                        <div className="flex items-center space-x-3 text-xs text-gray-400">
                          <span>{option.format === 'MP3' ? 'Quality' : 'Size'}: {option.resolution || 'Original'}</span>
                          <span>•</span>
                          <span>Format: {option.format}</span>
                          {option.size && (
                            <>
                              <span>•</span>
                              <span className="text-gray-300 font-mono">{option.size}</span>
                            </>
                          )}
                        </div>
                      </div>

                      <button
                        disabled={isDownloading}
                        onClick={() => handleDownload(option.label, option.url, option.format, undefined, option.filename, option.audioUrl)}
                        className={`px-6 py-3 rounded-xl font-bold text-sm transition-all flex items-center justify-center space-x-2 shadow-lg min-w-[160px] ${
                          isCompleted
                            ? 'bg-emerald-500 text-white'
                            : isDownloading
                            ? 'bg-gray-800 text-brand-400 cursor-wait'
                            : 'bg-gradient-to-r from-brand-600 to-brand-500 hover:from-brand-500 hover:to-brand-400 text-white shadow-brand-500/30'
                        }`}
                      >
                        {isDownloading ? (
                          <div className="flex items-center space-x-2">
                            <div className="w-4 h-4 border-2 border-brand-400 border-t-transparent rounded-full animate-spin"></div>
                            <span>{downloadProgress}%</span>
                          </div>
                        ) : isCompleted ? (
                          <div className="flex items-center space-x-2">
                            <CheckCircle2 className="w-4 h-4" />
                            <span>Downloaded!</span>
                          </div>
                        ) : (
                          <div className="flex items-center space-x-2">
                            <Download className="w-4 h-4" />
                            <span>Download Direct</span>
                          </div>
                        )}
                      </button>
                    </div>
                  );
                })}
              </div>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
