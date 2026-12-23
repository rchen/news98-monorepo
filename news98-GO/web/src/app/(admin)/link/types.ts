/** GET /link 的一列。image 是 DB 的相對路徑，image_url 是預覽網址。 */
export type SiteLink = {
  id: number;
  title: string;
  image: string;
  image_url: string;
  link: string;
  order: number;
  created_at: string;
  updated_at: string;
};
