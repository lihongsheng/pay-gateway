// A merchant can select only a built-in palette. Do not bind response data as styles.
export function checkoutTheme(theme) {
  const brand = typeof theme?.brand === 'string' ? theme.brand.trim() : ''
  return {
    brand: brand && Array.from(brand).length <= 24 ? brand : 'Pay Gateway',
    palette: ['indigo', 'teal', 'plum'].includes(theme?.palette) ? theme.palette : 'indigo'
  }
}
