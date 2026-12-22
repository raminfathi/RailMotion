/** @type {import('tailwindcss').Config} */
export default {
  content: ['./index.html', './src/**/*.{js,ts,jsx,tsx}'],
  theme: {
    extend: {
      colors: {
        etcs: {
          bg: '#070b14',
          panel: '#0e1525',
          border: '#1e293b',
          cyan: '#22d3ee',
          amber: '#f59e0b',
          red: '#ef4444',
          green: '#10b981',
        },
      },
    },
  },
  plugins: [],
};