--
-- PostgreSQL database dump
--


-- Dumped from database version 17.12
-- Dumped by pg_dump version 17.12

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: blocks; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.blocks (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    page_id uuid NOT NULL,
    "position" integer NOT NULL,
    text text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_blocks_position_non_negative CHECK (("position" >= 0))
);


--
-- Name: btw_links; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.btw_links (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    parent_page_id uuid NOT NULL,
    parent_block_id uuid,
    child_page_id uuid NOT NULL,
    anchor_quote text DEFAULT ''::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT chk_btw_links_no_self_loop CHECK ((parent_page_id <> child_page_id))
);


--
-- Name: pages; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.pages (
    id uuid NOT NULL,
    user_id uuid NOT NULL,
    pinned boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: blocks blocks_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT blocks_pkey PRIMARY KEY (id);


--
-- Name: btw_links btw_links_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.btw_links
    ADD CONSTRAINT btw_links_pkey PRIMARY KEY (id);


--
-- Name: pages pages_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_pkey PRIMARY KEY (id);


--
-- Name: blocks uq_blocks_user_page_id; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT uq_blocks_user_page_id UNIQUE (user_id, page_id, id);


--
-- Name: blocks uq_blocks_user_page_position; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT uq_blocks_user_page_position UNIQUE (user_id, page_id, "position") DEFERRABLE;


--
-- Name: btw_links uq_btw_links_user_child_page; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.btw_links
    ADD CONSTRAINT uq_btw_links_user_child_page UNIQUE (user_id, child_page_id);


--
-- Name: pages uq_pages_user_id_id; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT uq_pages_user_id_id UNIQUE (user_id, id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: idx_btw_links_user_parent_block; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_btw_links_user_parent_block ON public.btw_links USING btree (user_id, parent_page_id, parent_block_id) WHERE (parent_block_id IS NOT NULL);


--
-- Name: idx_btw_links_user_parent_page; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_btw_links_user_parent_page ON public.btw_links USING btree (user_id, parent_page_id, created_at, id);


--
-- Name: idx_pages_user_list; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_pages_user_list ON public.pages USING btree (user_id, pinned DESC, updated_at DESC, id DESC);


--
-- Name: blocks fk_blocks_page; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.blocks
    ADD CONSTRAINT fk_blocks_page FOREIGN KEY (user_id, page_id) REFERENCES public.pages(user_id, id) ON DELETE CASCADE;


--
-- Name: btw_links fk_btw_links_child_page; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.btw_links
    ADD CONSTRAINT fk_btw_links_child_page FOREIGN KEY (user_id, child_page_id) REFERENCES public.pages(user_id, id) ON DELETE CASCADE;


--
-- Name: btw_links fk_btw_links_parent_block; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.btw_links
    ADD CONSTRAINT fk_btw_links_parent_block FOREIGN KEY (user_id, parent_page_id, parent_block_id) REFERENCES public.blocks(user_id, page_id, id) ON DELETE SET NULL (parent_block_id);


--
-- Name: btw_links fk_btw_links_parent_page; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.btw_links
    ADD CONSTRAINT fk_btw_links_parent_page FOREIGN KEY (user_id, parent_page_id) REFERENCES public.pages(user_id, id) ON DELETE CASCADE;


--
-- Name: pages pages_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pages
    ADD CONSTRAINT pages_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--


