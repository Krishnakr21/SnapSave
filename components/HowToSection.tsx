'use client';

import React from 'react';
import { Copy, Link2, Download, ArrowRight, CheckCircle } from 'lucide-react';

export default function HowToSection() {
  const steps = [
    {
      num: '01',
      icon: Copy,
      title: 'Copy Instagram URL',
      desc: 'Open Instagram app or web. Navigate to the post, Reel, Story or Photo you want, tap Share icon and select "Copy Link".',
      badge: 'Step 1',
    },
    {
      num: '02',
      icon: Link2,
      title: 'Paste Link in SnapSave',
      desc: 'Paste the copied URL into the search box at the top of SnapSave page and click the red "Download" button.',
      badge: 'Step 2',
    },
    {
      num: '03',
      icon: Download,
      title: 'Save to Device',
      desc: 'Choose your desired resolution quality (1080p Full HD, 4K UHD, or MP3 Audio) and click Download to save immediately.',
      badge: 'Step 3',
    },
  ];

  return (
    <section className="py-20 px-4 sm:px-6 lg:px-8 max-w-7xl mx-auto border-t border-white/5">
      <div className="text-center space-y-4 max-w-3xl mx-auto mb-16">
        <span className="px-4 py-1.5 rounded-full bg-brand-500/10 border border-brand-500/20 text-brand-400 text-xs font-bold uppercase tracking-wider">
          Simple 3-Step Process
        </span>
        <h2 className="text-3xl sm:text-4xl font-black text-white tracking-tight">
          How to Download Instagram Media in <span className="gradient-text">3 Easy Steps</span>
        </h2>
        <p className="text-base text-gray-300">
          No software installation needed. Works directly in Safari, Chrome, Firefox, or Edge.
        </p>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-8 relative">
        {steps.map((st, idx) => {
          const Icon = st.icon;
          return (
            <div
              key={idx}
              className="glass-panel p-8 rounded-3xl border border-white/10 relative overflow-hidden group hover:border-brand-500/30 transition-all"
            >
              <div className="absolute top-4 right-6 text-5xl font-black text-white/5 group-hover:text-brand-500/10 transition-colors">
                {st.num}
              </div>

              <div className="inline-flex items-center justify-center w-14 h-14 rounded-2xl bg-brand-500/20 text-brand-400 border border-brand-500/30 mb-6 group-hover:scale-110 transition-transform">
                <Icon className="w-7 h-7" />
              </div>

              <span className="inline-block px-3 py-1 rounded-md bg-white/5 text-gray-300 text-xs font-mono font-bold mb-3">
                {st.badge}
              </span>

              <h3 className="text-xl font-bold text-white mb-2">{st.title}</h3>
              <p className="text-sm text-gray-300 leading-relaxed">{st.desc}</p>
            </div>
          );
        })}
      </div>
    </section>
  );
}
