'use client';

import React from 'react';
import { Download, Instagram, Heart, ShieldAlert } from 'lucide-react';

interface FooterProps {
  setActiveTab: (tab: string) => void;
}

export default function Footer({ setActiveTab }: FooterProps) {
  return (
    <footer className="glass-panel border-t border-white/10 bg-slate-950/80 pt-16 pb-12 text-gray-400 text-sm">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 space-y-12">
        <div className="grid grid-cols-1 md:grid-cols-4 gap-8">
          {/* Column 1 - Brand info */}
          <div className="md:col-span-1 space-y-4">
            <div className="flex items-center space-x-3" onClick={() => setActiveTab('all')}>
              <div className="w-10 h-10 rounded-xl bg-gradient-to-tr from-brand-600 to-pink-600 flex items-center justify-center text-white font-bold shadow-lg">
                <Download className="w-5 h-5" />
              </div>
              <span className="text-xl font-black text-white">
                Snap<span className="gradient-text">Save</span>
              </span>
            </div>
            <p className="text-xs text-gray-400 leading-relaxed">
              SnapSave is the premier free online Instagram downloader tool to download videos, reels, photos, stories, and IGTV content in full HD 1080p and 4K quality.
            </p>
          </div>

          {/* Column 2 - Tools */}
          <div className="space-y-3">
            <h4 className="text-xs font-bold text-white uppercase tracking-wider">Instagram Tools</h4>
            <ul className="space-y-2 text-xs">
              <li>
                <button onClick={() => setActiveTab('video')} className="hover:text-brand-400 transition-colors">
                  Instagram IGTV Video Downloader
                </button>
              </li>
              <li>
                <button onClick={() => setActiveTab('reels')} className="hover:text-brand-400 transition-colors">
                  Instagram Reels Downloader
                </button>
              </li>
              <li>
                <button onClick={() => setActiveTab('photo')} className="hover:text-brand-400 transition-colors">
                  Instagram Post Downloader
                </button>
              </li>
              <li>
                <button onClick={() => setActiveTab('story')} className="hover:text-brand-400 transition-colors">
                  Instagram Story Downloader
                </button>
              </li>
              <li>
                <button onClick={() => setActiveTab('audio')} className="hover:text-brand-400 transition-colors">
                  Instagram Audio Extractor
                </button>
              </li>
            </ul>
          </div>

          {/* Column 3 - Popular Keywords */}
          <div className="space-y-3">
            <h4 className="text-xs font-bold text-white uppercase tracking-wider">Popular Searches</h4>
            <ul className="space-y-2 text-xs">
              <li className="hover:text-gray-200">Download IG Reel HD</li>
              <li className="hover:text-gray-200">SnapInsta Alternative 2026</li>
              <li className="hover:text-gray-200">Save Instagram Story Free</li>
              <li className="hover:text-gray-200">Instagram Photo Downloader 4K</li>
              <li className="hover:text-gray-200">Reel MP3 Audio Converter</li>
            </ul>
          </div>

          {/* Column 4 - Legal & Disclaimer */}
          <div className="space-y-3">
            <h4 className="text-xs font-bold text-white uppercase tracking-wider">Disclaimer</h4>
            <p className="text-xs text-gray-500 leading-relaxed">
              SnapSave is not affiliated, endorsed, or sponsored by Instagram™ or Meta Platforms, Inc. All rights to trademarks, media content, and logos belong to their respective owners.
            </p>
          </div>
        </div>

        {/* Bottom Bar */}
        <div className="pt-8 border-t border-white/5 flex flex-col sm:flex-row items-center justify-between gap-4 text-xs text-gray-500">
          <p>© {new Date().getFullYear()} SnapSave.app. All rights reserved.</p>
          <div className="flex items-center space-x-6">
            <a href="#" className="hover:text-gray-300">Privacy Policy</a>
            <a href="#" className="hover:text-gray-300">Terms of Service</a>
            <a href="#" className="hover:text-gray-300">Contact Us</a>
          </div>
        </div>
      </div>
    </footer>
  );
}
