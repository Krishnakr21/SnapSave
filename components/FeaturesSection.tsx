'use client';

import React from 'react';
import { Zap, ShieldCheck, Sparkles, Smartphone, Download, Check, Layers, HardDrive } from 'lucide-react';

export default function FeaturesSection() {
  const features = [
    {
      icon: Zap,
      title: 'Ultra Fast CDN Downloading',
      desc: 'Powered by high-speed global mirror servers so you can download 4K & 1080p Instagram videos and Reels without delay.',
      color: 'from-amber-500 to-brand-500',
    },
    {
      icon: ShieldCheck,
      title: '100% Safe & Anonymous',
      desc: 'No account registration or login required. Download content completely privately without leaving any digital trace.',
      color: 'from-emerald-500 to-teal-500',
    },
    {
      icon: Sparkles,
      title: 'Original Full HD / 4K Quality',
      desc: 'SnapSave downloads media in its native original resolution without compression or loss of audio bitrate.',
      color: 'from-pink-500 to-rose-500',
    },
    {
      icon: Layers,
      title: 'Multi-Slide Carousel Downloader',
      desc: 'Download all photos and videos from multi-item Instagram carousel posts in a single zip package or individually.',
      color: 'from-blue-500 to-indigo-500',
    },
    {
      icon: Smartphone,
      title: 'Works on All Devices',
      desc: 'Fully optimized for iPhone (iOS), Android phones, iPad, macOS, Windows PCs, and Linux browsers without installing any app.',
      color: 'from-purple-500 to-violet-500',
    },
    {
      icon: HardDrive,
      title: 'Unlimited Downloads Free',
      desc: 'Zero hidden fees, zero subscription paywalls, and unlimited downloads forever for all users globally.',
      color: 'from-brand-500 to-orange-500',
    },
  ];

  return (
    <section className="py-20 px-4 sm:px-6 lg:px-8 max-w-7xl mx-auto relative">
      <div className="text-center space-y-4 max-w-3xl mx-auto mb-16">
        <div className="inline-flex items-center space-x-2 px-4 py-1.5 rounded-full bg-brand-500/10 border border-brand-500/20 text-brand-400 text-xs font-bold uppercase tracking-wider">
          <Sparkles className="w-3.5 h-3.5" />
          <span>Why Choose SnapSave</span>
        </div>
        <h2 className="text-3xl sm:text-4xl font-black text-white tracking-tight">
          The Ultimate <span className="gradient-text">Instagram Downloader</span> Platform
        </h2>
        <p className="text-base text-gray-300">
          Built for speed, privacy, and maximum clarity. Download any Instagram content effortlessly.
        </p>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-8">
        {features.map((feat, idx) => {
          const Icon = feat.icon;
          return (
            <div
              key={idx}
              className="glass-card rounded-3xl p-8 border border-white/5 hover:border-white/20 transition-all duration-300 group hover:-translate-y-1"
            >
              <div className={`w-14 h-14 rounded-2xl bg-gradient-to-br ${feat.color} p-3 text-white shadow-lg mb-6 group-hover:scale-110 transition-transform`}>
                <Icon className="w-full h-full" />
              </div>
              <h3 className="text-xl font-bold text-white mb-2">{feat.title}</h3>
              <p className="text-sm text-gray-300 leading-relaxed">{feat.desc}</p>
            </div>
          );
        })}
      </div>
    </section>
  );
}
