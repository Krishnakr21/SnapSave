'use client';

import React, { useState } from 'react';
import { Download, Instagram, Image, Film, UserCheck, Music, Globe, Sparkles, User, Bookmark } from 'lucide-react';

interface HeaderProps {
  activeTab: string;
  setActiveTab: (tab: string) => void;
}

export default function Header({ activeTab, setActiveTab }: HeaderProps) {
  const [selectedLang, setSelectedLang] = useState('English');

  const navItems = [
    { id: 'all', label: 'All-in-One', icon: Sparkles },
    { id: 'reels', label: 'Reels', icon: Film },
    { id: 'photo', label: 'Post', icon: Image },
    { id: 'story', label: 'Story', icon: UserCheck },
    { id: 'audio', label: 'Audio / MP3', icon: Music },
    { id: 'profile', label: 'Profile Pic', icon: User },
    { id: 'highlights', label: 'Highlights', icon: Bookmark },
  ];

  const languages = ['English', 'Español', 'Français', 'Deutsch', 'Bahasa Indonesia', 'Português', 'Tiếng Việt'];

  return (
    <header className="lg:sticky top-0 z-50 glass-panel border-b border-white/10 backdrop-blur-xl">
      <div className="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        <div className="flex flex-wrap xl:flex-nowrap items-center justify-between gap-x-4 gap-y-3 py-3 xl:h-20 xl:py-0">
          {/* Logo */}
          <div className="flex items-center space-x-3 cursor-pointer shrink-0" onClick={() => setActiveTab('all')}>
            <div className="relative flex items-center justify-center w-11 h-11 rounded-2xl bg-gradient-to-tr from-brand-600 via-pink-600 to-amber-500 shadow-lg shadow-brand-500/30 group transition-all duration-300 hover:scale-105">
              <Download className="w-5 h-5 text-white transition-transform group-hover:-translate-y-0.5" />
              <div className="absolute -bottom-1 -right-1 bg-black rounded-full p-0.5">
                <Instagram className="w-3.5 h-3.5 text-pink-500" />
              </div>
            </div>
            <div>
              <div className="flex items-center space-x-2">
                <span className="text-xl font-black tracking-tight text-white">
                  Snap<span className="gradient-text">Save</span>
                </span>
                <span className="px-2 py-0.5 text-[10px] font-bold uppercase tracking-wider bg-brand-500/20 text-brand-400 border border-brand-500/30 rounded-full">
                  v2026 Pro
                </span>
              </div>
              <p className="text-[11px] text-gray-400 font-medium">Free Instagram Downloader HD</p>
            </div>
          </div>

          {/* Every tool is always visible: a grid on phones, one row on larger screens */}
          <nav
            aria-label="Download tools"
            className="order-last xl:order-none w-full xl:w-auto grid grid-cols-4 md:flex md:justify-center gap-1 bg-white/5 p-1.5 rounded-2xl border border-white/5"
          >
            {navItems.map((item) => {
              const Icon = item.icon;
              const isActive = activeTab === item.id;
              return (
                <button
                  key={item.id}
                  onClick={() => setActiveTab(item.id)}
                  aria-current={isActive ? 'page' : undefined}
                  className={`flex flex-col md:flex-row items-center justify-center gap-1 md:gap-1.5 px-1 md:px-3 py-2 rounded-xl text-[11px] md:text-xs font-semibold whitespace-nowrap transition-all duration-200 ${
                    isActive
                      ? 'bg-gradient-to-r from-brand-600 to-brand-500 text-white shadow-lg shadow-brand-500/25'
                      : 'text-gray-300 hover:text-white hover:bg-white/10'
                  }`}
                >
                  <Icon className={`w-4 h-4 md:w-3.5 md:h-3.5 ${isActive ? 'text-white' : 'text-gray-400'}`} />
                  <span>{item.label}</span>
                </button>
              );
            })}
          </nav>

          {/* Right Action / Language Selector */}
          <div className="hidden md:flex items-center space-x-3 shrink-0">
            <div className="relative group">
              <button className="flex items-center space-x-2 px-3 py-2 rounded-xl text-xs font-medium text-gray-300 bg-white/5 border border-white/10 hover:bg-white/10 transition-colors">
                <Globe className="w-4 h-4 text-gray-400" />
                <span>{selectedLang}</span>
              </button>
              <div className="absolute right-0 mt-2 w-48 bg-slate-900 border border-white/10 rounded-2xl shadow-2xl p-2 hidden group-hover:block backdrop-blur-2xl z-50">
                {languages.map((lang) => (
                  <button
                    key={lang}
                    onClick={() => setSelectedLang(lang)}
                    className="w-full text-left px-3 py-2 rounded-xl text-xs font-medium text-gray-300 hover:bg-brand-500/20 hover:text-brand-300 transition-colors"
                  >
                    {lang}
                  </button>
                ))}
              </div>
            </div>

            <div className="hidden min-[1400px]:flex items-center space-x-1.5 px-3 py-1.5 rounded-full bg-emerald-500/10 border border-emerald-500/20 text-emerald-400 text-xs font-semibold">
              <span className="w-2 h-2 rounded-full bg-emerald-400 animate-ping"></span>
              <span>100% Free & Safe</span>
            </div>
          </div>
        </div>
      </div>
    </header>
  );
}
