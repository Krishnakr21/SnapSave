'use client';

import React, { useState } from 'react';
import { ChevronDown, HelpCircle, Sparkles } from 'lucide-react';

export default function FaqSection() {
  const [openIndex, setOpenIndex] = useState<number | null>(0);

  const faqs = [
    {
      q: 'What is SnapSave and is it free to use?',
      a: 'SnapSave is a free online Instagram downloader tool that allows you to download Instagram videos, Reels, photos, stories, and IGTV directly to your phone or computer in original High Definition (1080p / 4K) quality. It is 100% free with unlimited downloads.',
    },
    {
      q: 'How do I download Instagram Reels in 4K or 1080p HD?',
      a: 'Simply copy the link of the Instagram Reel, paste it into the search box on SnapSave, click Download, and select 1080p Full HD or 4K resolution. The video file will save directly to your device gallery or downloads folder.',
    },
    {
      q: 'Do I need to sign in or provide my Instagram password?',
      a: 'No! SnapSave does not require any account registration, email, or password login. You can download media completely anonymously.',
    },
    {
      q: 'Can I download private Instagram posts or stories?',
      a: 'SnapSave supports downloading public Instagram content (Videos, Reels, Stories, Highlights, Photos). For private posts, you can only download if the account owner has allowed public visibility.',
    },
    {
      q: 'Where are downloaded Instagram videos saved on my phone?',
      a: 'On Android devices, videos are saved in your default "Downloads" folder and visible in your Gallery app. On iPhone (iOS), downloads are saved to the "Files" app or Safari downloads manager, where you can tap "Save Video" to send it to your Camera Roll.',
    },
    {
      q: 'Does SnapSave support downloading audio MP3 from Instagram Reels?',
      a: 'Yes! SnapSave automatically extracts audio from Reels and video posts, allowing you to download crystal clear 320kbps MP3 audio files with one click.',
    },
  ];

  return (
    <section className="py-20 px-4 sm:px-6 lg:px-8 max-w-4xl mx-auto border-t border-white/5">
      <div className="text-center space-y-4 mb-16">
        <span className="px-4 py-1.5 rounded-full bg-brand-500/10 border border-brand-500/20 text-brand-400 text-xs font-bold uppercase tracking-wider">
          Got Questions?
        </span>
        <h2 className="text-3xl sm:text-4xl font-black text-white tracking-tight">
          Frequently Asked <span className="gradient-text">Questions</span>
        </h2>
        <p className="text-base text-gray-300">
          Everything you need to know about using SnapSave Instagram Downloader.
        </p>
      </div>

      <div className="space-y-4">
        {faqs.map((faq, idx) => {
          const isOpen = openIndex === idx;
          return (
            <div
              key={idx}
              className="glass-panel rounded-2xl border border-white/10 overflow-hidden transition-all duration-200"
            >
              <button
                onClick={() => setOpenIndex(isOpen ? null : idx)}
                className="w-full p-6 text-left flex items-center justify-between space-x-4 hover:bg-white/5 transition-colors"
              >
                <span className="text-base sm:text-lg font-bold text-white flex items-center space-x-3">
                  <HelpCircle className="w-5 h-5 text-brand-400 shrink-0" />
                  <span>{faq.q}</span>
                </span>
                <ChevronDown className={`w-5 h-5 text-gray-400 transition-transform duration-300 shrink-0 ${isOpen ? 'rotate-180 text-brand-400' : ''}`} />
              </button>

              {isOpen && (
                <div className="px-6 pb-6 pt-2 text-sm text-gray-300 leading-relaxed border-t border-white/5 animate-in fade-in duration-200">
                  {faq.a}
                </div>
              )}
            </div>
          );
        })}
      </div>
    </section>
  );
}
