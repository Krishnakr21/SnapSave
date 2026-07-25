'use client';

import React, { useState } from 'react';
import Header from '@/components/Header';
import DownloaderSection from '@/components/DownloaderSection';
import FeaturesSection from '@/components/FeaturesSection';
import HowToSection from '@/components/HowToSection';
import FaqSection from '@/components/FaqSection';
import Footer from '@/components/Footer';

export default function Home() {
  const [activeTab, setActiveTab] = useState('all');

  const handleTabChange = (newTab: string) => {
    setActiveTab(newTab);
  };

  return (
    <main className="min-h-screen bg-slate-950 text-white selection:bg-brand-500 selection:text-white">
      {/* Top Navbar */}
      <Header activeTab={activeTab} setActiveTab={handleTabChange} />

      {/* Main Downloader Hero Section */}
      <DownloaderSection activeTab={activeTab} setActiveTab={handleTabChange} />

      {/* Features Grid */}
      <FeaturesSection />

      {/* How to Use Visual Guide */}
      <HowToSection />

      {/* Frequently Asked Questions */}
      <FaqSection />

      {/* Footer */}
      <Footer setActiveTab={handleTabChange} />
    </main>
  );
}
