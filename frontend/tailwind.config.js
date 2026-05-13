/** @type {import('tailwindcss').Config} */
module.exports = {
  content: [
    "./app/**/*.{js,ts,jsx,tsx}",
    "./components/**/*.{js,ts,jsx,tsx}",
  ],
  theme: {
    extend: {
      colors: {
        border: "#1e2330",
        background: "#07080a",
        card: "#0e1016",
        surface: "#0e1016",
        surface2: "#161921",
        accent: "#00e5ff",
        accent2: "#7c3aed",
        text: "#e8ecf5",
        muted: "#6b7a99",
      },
      borderRadius: {
        lg: "10px",
        md: "8px",
        sm: "6px",
      },
    },
  },
  plugins: [],
};
