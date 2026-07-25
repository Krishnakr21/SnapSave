'use client';

import React from 'react';
import { AlertCircle, Lock, FileX2, ShieldAlert, Sparkles, RefreshCw, Search, UserX } from 'lucide-react';

interface ErrorStateCardProps {
  errorCode?: string;
  message: string;
  onRetry: () => void;
}

export default function ErrorStateCard({ errorCode = 'ERR_GENERIC', message, onRetry }: ErrorStateCardProps) {
  const getIconAndTitle = () => {
    switch (errorCode) {
      case 'ERR_PRIVATE':
        return {
          icon: Lock,
          title: 'Private Account / Content',
          color: 'text-amber-400 bg-amber-500/10 border-amber-500/30',
        };
      case 'ERR_DELETED':
      case 'ERR_USER_NOT_FOUND':
        return {
          icon: UserX,
          title: 'Content or User Not Found',
          color: 'text-rose-400 bg-rose-500/10 border-rose-500/30',
        };
      case 'ERR_RATE_LIMIT':
        return {
          icon: ShieldAlert,
          title: 'Rate Limit Reached',
          color: 'text-red-400 bg-red-500/10 border-red-500/30',
        };
      case 'ERR_NO_STORY':
      case 'ERR_NO_HIGHLIGHTS':
      case 'ERR_NO_AUDIO':
        return {
          icon: FileX2,
          title: 'No Content Available',
          color: 'text-yellow-400 bg-yellow-500/10 border-yellow-500/30',
        };
      case 'ERR_INVALID_URL':
      case 'ERR_NOT_A_REEL':
      case 'ERR_INVALID_INPUT':
        return {
          icon: Search,
          title: 'Invalid Input or URL',
          color: 'text-brand-400 bg-brand-500/10 border-brand-500/30',
        };
      default:
        return {
          icon: AlertCircle,
          title: 'Unable to Retrieve Content',
          color: 'text-gray-300 bg-white/5 border-white/10',
        };
    }
  };

  const { icon: Icon, title, color } = getIconAndTitle();

  return (
    <div className="w-full glass-panel rounded-3xl p-8 sm:p-12 border border-white/10 shadow-2xl text-center space-y-6 max-w-2xl mx-auto animate-in fade-in duration-300">
      <div className={`w-20 h-20 rounded-3xl ${color} border flex items-center justify-center mx-auto shadow-xl`}>
        <Icon className="w-10 h-10" />
      </div>

      <div className="space-y-2">
        <h3 className="text-2xl font-black text-white tracking-tight">{title}</h3>
        <p className="text-sm sm:text-base text-gray-300 font-medium leading-relaxed max-w-md mx-auto">
          {message}
        </p>
      </div>

      <div className="pt-4 flex items-center justify-center space-x-4">
        <button
          onClick={onRetry}
          className="px-6 py-3 rounded-2xl bg-gradient-to-r from-brand-600 to-brand-500 hover:from-brand-500 hover:to-brand-400 text-white font-bold text-sm shadow-lg shadow-brand-500/30 flex items-center space-x-2 transition-all hover:scale-105 active:scale-95"
        >
          <RefreshCw className="w-4 h-4" />
          <span>Try Again</span>
        </button>
      </div>
    </div>
  );
}
